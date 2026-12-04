package editions_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/support/siteprocess"
	"github.com/reina0721/dokidoki/backend/tests/support/testcheckout"
)

type identitySite struct {
	client *http.Client
	url    string
}
type identityResponse struct {
	Success              bool
	Message, UUID, Token string
	UID                  int64
	Result               json.RawMessage
	Invitation           struct {
		Code string `json:"invitationCode"`
	} `json:"invitationCodeResult"`
	cookies []*http.Cookie
	err     error
}

func (s identitySite) request(ctx context.Context, method, route, payload, credentials string) (result identityResponse) {
	req, err := http.NewRequestWithContext(ctx, method, s.url+route, strings.NewReader(payload))
	if err != nil {
		result.err = err
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://identity.example")
	req.Header.Set("Cookie", credentials)
	res, err := s.client.Do(req)
	if err != nil {
		result.err = err
		return
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		result.err = err
		return
	}
	if res.StatusCode != 200 {
		result.err = fmt.Errorf("HTTP status %d", res.StatusCode)
		return
	}
	result.err = json.Unmarshal(raw, &result)
	result.cookies = res.Cookies()
	return
}
func (s identitySite) call(t *testing.T, ok bool, method, path, body, cookie string) identityResponse {
	t.Helper()
	r := s.request(t.Context(), method, path, body, cookie)
	if r.err != nil || r.Success != ok {
		t.Fatalf("%s: success=%v message=%q error=%v", path, r.Success, r.Message, r.err)
	}
	return r
}
func (s identitySite) forbidden(t *testing.T, member identityState) {
	t.Helper()
	const route = "/rbac/getRbacApiPath"
	req, err := http.NewRequestWithContext(t.Context(), "GET", s.url+route+"?page=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookiesFor(member))
	req.Header.Set("Origin", "https://identity.example")
	res, err := s.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	want := "用户 UUID: " + member.UUID + " 在访问 " + route + " 的权限不足，或者用户不存在"
	if err != nil || res.StatusCode != 403 || res.Header.Get("Content-Type") != "text/plain; charset=utf-8" || string(raw) != want || len(res.Cookies()) != 0 {
		t.Fatal("unexpected path denial", res.StatusCode, err)
	}
}
func (s identitySite) challenge(t *testing.T, db identityDatabase, peer *smtpPeer, email, mode string) (string, receiptState) {
	t.Helper()
	completed := make(chan identityResponse, 1)
	payload := fmt.Sprintf(`{"email":%q,"exclusiveBusinessName":"registration"}`, email)
	before := db.state(email, "")
	go func() {
		completed <- s.request(t.Context(), "POST", "/user/sendGeneralEmailVerificationCode", payload, "")
	}()
	var item incomingMail
	select {
	case item = <-peer.received:
	case err := <-peer.failures:
		t.Fatalf("mail peer: %v", err)
	case result := <-completed:
		t.Fatalf("send ended before DATA: %q %v", result.Message, result.err)
	case <-time.After(20 * time.Second):
		t.Fatal("mail did not reach peer")
	}
	defer func() {
		select {
		case item.finish <- "lost":
		default:
		}
	}()
	pending := db.state(email, "")
	if item.address != email || len(pending.Code) != 6 || !strings.Contains(item.body, pending.Code) || len(pending.Receipts) != len(before.Receipts)+1 {
		t.Fatal("accepted SMTP envelope or message did not match independent reserved challenge")
	}
	receipt := pending.Receipts[len(pending.Receipts)-1]
	if receipt.Outcome != "reserved" || receipt.Restoration != "pending" || receipt.Revision != 1 || !receipt.Open {
		t.Fatal("reservation was not independently visible before DATA result", receipt)
	}
	if mode == "superseded" {
		db.do("supersede", email, "")
		item.finish <- "reject"
	} else {
		item.finish <- mode
	}
	result := <-completed
	if result.err != nil || result.Success != (mode == "accept") {
		t.Fatal("unexpected send response", result.Message, result.err)
	}
	after := db.state(email, "")
	receipt = after.Receipts[len(after.Receipts)-1]
	outcome, restoration, open := "accepted", "none", false
	switch mode {
	case "lost":
		outcome, restoration, open = "unknown", "restored", true
	case "reject":
		outcome, restoration = "rejected", "restored"
	case "superseded":
		outcome, restoration = "rejected", "superseded"
	}
	if receipt.Outcome != outcome || receipt.Restoration != restoration || receipt.Open != open || receipt.Revision != 2 {
		t.Fatal("receipt final disposition", receipt)
	}
	if mode == "superseded" && after.Code != "updated-generation" {
		t.Fatal("late restore overwrote successor")
	}
	if mode != "accept" && mode != "superseded" && after.Code != "" {
		t.Fatal("failed first delivery did not restore absent challenge")
	}
	return pending.Code, receipt
}

type mailReview struct {
	Items []struct {
		ID       string
		Revision int64
	}
	Failure      string
	Acknowledged bool
}

func review(t *testing.T, bin string, env []string, action, id string, rev int64, want int, private ...string) mailReview {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = t.TempDir()
	cmd.Env = append(testcheckout.RuntimeEnv(), env...)
	cmd.Env = append(cmd.Env, "VERIFICATION_DELIVERY_ACTION="+action, "VERIFICATION_DELIVERY_BEFORE="+time.Now().UTC().Format(time.RFC3339Nano))
	if id != "" {
		cmd.Env = append(cmd.Env, "VERIFICATION_DELIVERY_ID="+id, "VERIFICATION_DELIVERY_REVISION="+strconv.FormatInt(rev, 10))
	}
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	if code != want {
		t.Fatalf("review %s exit=%d, want %d", action, code, want)
	}
	for _, secret := range append(private, "verificationCode", "registration@example.test", "mongodb://") {
		if secret != "" && (strings.Contains(out.String(), secret) || strings.Contains(stderr.String(), secret)) {
			t.Fatal("mail ops exposed private challenge data")
		}
	}
	var reply mailReview
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
			t.Fatal("invalid mail ops output", err)
		}
	}
	return reply
}
func registrationBody(email, name, code, invite string) string {
	return fmt.Sprintf(`{"email":%q,"username":%q,"verificationCode":%q,"passwordHash":"fixture-password","invitationCode":%q}`, email, name, code, invite)
}
func cookiesFor(s identityState) string {
	return fmt.Sprintf("uid=%d; uuid=%s; token=%s", s.UID, s.UUID, s.Token)
}
func checkRegistered(t *testing.T, reply identityResponse, s identityState, mail string) {
	t.Helper()
	if reply.err != nil || !reply.Success || s.UUID == "" || s.Token == "" || s.Hint == "" || s.UID != reply.UID || s.UUID != reply.UUID || s.Token != reply.Token || s.ClaimUID != s.UID || s.ClaimUUID != s.UUID || !s.Used || s.Accounts != s.Profiles || s.Accounts != s.Settings || len(reply.cookies) != 5 {
		t.Fatal("registration response, invitation or initialized records differ from independent storage")
	}
	names := []string{"token", "email", "uid", "uuid", "user-data-bootstrap-hint"}
	vals := []string{s.Token, mail, strconv.FormatInt(s.UID, 10), s.UUID, "undefined"}
	for i, c := range reply.cookies {
		sameSite := http.SameSiteStrictMode
		if i == 2 || i == 4 {
			sameSite = http.SameSiteLaxMode
		}
		if c.Name != names[i] || c.Value != vals[i] || c.Path != "/" || !c.HttpOnly || !c.Secure || c.MaxAge != 31536000 || c.SameSite != sameSite {
			t.Fatal("registration cookie order, value or policy", i)
		}
	}
}
func TestIdentityServerAndMailEditions(t *testing.T) {
	for _, edition := range []string{"sqlite", "mongo"} {
		t.Run(edition, func(t *testing.T) {
			server := buildEditionCommand(t, edition, "server", "serverfull", filepath.Join("testdata", edition, "identity-server.json"), []string{"extensions/domains/identity/rbac/adapters/" + edition, "extensions/domains/identity/accounts", "extensions/domains/identity/verification", "extensions/integrations/smtp"})
			ops := buildEditionCommand(t, edition, "mail-delivery-ops", "maildeliveryops", filepath.Join("testdata", edition, "mail-ops.json"), []string{"extensions/domains/identity/verification/adapters/" + edition})
			if edition == "sqlite" {
				missing := filepath.Join(t.TempDir(), "absent.db")
				review(t, ops, []string{"SQLITE_PATH=" + missing}, "list", "", 0, 1)
				if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("inspection created a missing database", err)
				}
			}
			db := identityStorage(t, edition)
			smtp := verificationPeer(t)
			env := append(slices.Clone(db.Writer), smtp.settings...)
			env = append(env, "CORS_ALLOWED_ORIGINS=https://identity.example", "ADMISSION_ALLOWED_ORIGINS=https://identity.example", "ADMISSION_ENFORCE_ORIGIN=guarded")
			start := func() (identitySite, func()) {
				c, u, stop := siteprocess.StartWithReadiness(t, server, t.TempDir(), env, http.StatusOK)
				return identitySite{c, u}, stop
			}
			site, stop := start()
			code, lost := site.challenge(t, db, smtp, "uncertain@example.test", "lost")
			site.challenge(t, db, smtp, "refused@example.test", "reject")
			site.challenge(t, db, smtp, "superseded@example.test", "superseded")
			listed := review(t, ops, db.Reader, "list", "", 0, 0, code)
			if len(listed.Items) != 1 || listed.Items[0].ID != lost.ID || listed.Items[0].Revision != lost.Revision {
				t.Fatal("review did not return the sole open receipt")
			}
			if r := review(t, ops, db.Reader, "acknowledge", lost.ID, lost.Revision, 1, code); r.Failure != "operation_failed" {
				t.Fatal(r.Failure)
			}
			assertUnchanged := func() {
				for _, r := range db.state("uncertain@example.test", "").Receipts {
					if r.ID == lost.ID && r == lost {
						return
					}
				}
				t.Fatal("unaccepted review changed the open receipt")
			}
			assertUnchanged()
			if r := review(t, ops, db.Confirm, "acknowledge", lost.ID, lost.Revision+1, 1, code); r.Failure != "changed_or_closed" {
				t.Fatal(r.Failure)
			}
			assertUnchanged()
			if r := review(t, ops, db.Confirm, "acknowledge", lost.ID, lost.Revision, 0, code); !r.Acknowledged {
				t.Fatal("receipt review was not acknowledged")
			}
			stop()
			site, stop = start()
			if r := review(t, ops, db.Confirm, "acknowledge", lost.ID, lost.Revision, 1, code); r.Failure != "changed_or_closed" {
				t.Fatal(r.Failure)
			}
			if r := review(t, ops, db.Reader, "list", "", 0, 0); len(r.Items) != 0 {
				t.Fatal("closed receipt still listed")
			}
			const admin = "registration@example.test"
			const invite = "KIRA-AAAA-BBBB"
			db.do("invite", "", invite)
			code, _ = site.challenge(t, db, smtp, admin, "accept")
			ok := site.call(t, true, "POST", "/user/registering", registrationBody(admin, "testerA", code, invite), "")
			adminState := db.state(admin, invite)
			checkRegistered(t, ok, adminState, admin)
			const fail = "rollback@example.test"
			const spare = "KIRA-CCCC-DDDD"
			db.do("invite", "", spare)
			code, _ = site.challenge(t, db, smtp, fail, "accept")
			db.do("block-profile", "", "")
			site.call(t, false, "POST", "/user/registering", registrationBody(fail, "testerB", code, spare), "")
			db.do("allow-profile", "", "")
			rollback := db.state(fail, spare)
			if rollback.UUID != "" || rollback.ClaimUID != 0 || rollback.Accounts != adminState.Accounts || rollback.Profiles != adminState.Profiles || rollback.Settings != adminState.Settings || rollback.Counter != adminState.Counter || !rollback.Used {
				t.Fatal("registration failure left a partial transaction or failed to consume its preceding proof")
			}
			emails := [2]string{"left@example.test", "right@example.test"}
			var codes [2]string
			for i, email := range emails {
				codes[i], _ = site.challenge(t, db, smtp, email, "accept")
			}
			type concurrent struct {
				idx    int
				result identityResponse
			}
			done := make(chan concurrent, 2)
			barrier := make(chan struct{})
			for i, email := range emails {
				go func() {
					<-barrier
					done <- concurrent{i, site.request(t.Context(), "POST", "/user/registering", registrationBody(email, fmt.Sprintf("tester%d", i), codes[i], spare), "")}
				}()
			}
			close(barrier)
			var member identityState
			for range emails {
				m := <-done
				if m.result.err != nil {
					t.Fatal(m.result.err)
				}
				if m.result.Success {
					if member.UID != 0 {
						t.Fatal("one invitation admitted two registrations")
					}
					member = db.state(emails[m.idx], spare)
					checkRegistered(t, m.result, member, emails[m.idx])
				}
			}
			if member.UID != adminState.UID+1 || member.Accounts != 2 || member.Profiles != 2 || member.Settings != 2 || member.Counter != member.UID {
				t.Fatal("competition did not commit exactly one full registration")
			}
			db.do("operator", admin, "")
			login := site.call(t, true, "POST", "/user/login", fmt.Sprintf(`{"email":%q,"passwordHash":"fixture-password"}`, admin), "")
			adminState = db.state(admin, invite)
			if login.Token != "" && login.Token != adminState.Token {
				t.Fatal("login token differs from committed value")
			}
			actor, target := cookiesFor(adminState), cookiesFor(member)
			const route = "/rbac/getRbacApiPath"
			const read = "/rbac/getRbacApiPath?page=1"
			site.forbidden(t, member)
			site.call(t, true, "POST", "/rbac/createRbacApiPath", `{"apiPath":"/rbac/getRbacApiPath"}`, actor)
			site.call(t, true, "POST", "/rbac/createRbacRole", `{"roleName":"reader"}`, actor)
			site.call(t, true, "POST", "/rbac/updateApiPathPermissionsForRole", fmt.Sprintf(`{"roleName":"reader","apiPathPermissions":[%q]}`, route), actor)
			assign := func(list string) {
				site.call(t, true, "POST", "/rbac/adminUpdateUserRole", fmt.Sprintf(`{"uid":%d,"newRoles":%s}`, member.UID, list), actor)
			}
			assign(`["reader"]`)
			site.call(t, true, "GET", read, "", target)
			details := site.call(t, true, "GET", "/rbac/adminGetUserRolesByUid?uid="+strconv.FormatInt(member.UID, 10), "", actor)
			if !bytes.Contains(details.Result, []byte(`"roleName":"reader"`)) {
				t.Fatal("granted role absent from identity projection")
			}
			db.do("age-issuer", member.UUID, "")
			issued := site.call(t, true, "POST", "/user/createInvitationCode", "{}", target)
			if issued.Message != "生成邀请码成功" || issued.Invitation.Code == "" {
				t.Fatal("eligible account did not issue an invitation")
			}
			if got := db.state("", issued.Invitation.Code); got.Issuer != member.UID {
				t.Fatal("issued invitation did not persist")
			}
			assign("[]")
			site.forbidden(t, member)
			stop()
			site, stop = start()
			defer stop()
			site.forbidden(t, member)
			if current := db.state(admin, invite); current.UUID != adminState.UUID || current.Token != adminState.Token {
				t.Fatal("restart lost committed identity")
			}
			select {
			case <-smtp.received:
				t.Fatal("retry delivered an extra message")
			case err := <-smtp.failures:
				t.Fatal(err)
			default:
			}
		})
	}
}

func TestIdentitySQLiteRoleRelations(t *testing.T) {
	const name = "TestSQLiteRoleRelationsProjectionAndConcurrentDeletion"
	output := goCommand(t, filepath.Join("..", ".."), "", "test", "-mod=readonly", "-count=1", "-v", "-run", "^"+name+"$", "./tests/editions/testdata/rbac-sqlite")
	if !strings.Contains(output, "--- PASS: "+name+" (") {
		t.Fatal("missing real SQLite role contract")
	}
}
