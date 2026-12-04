package mongo

import (
	"context"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/mongo/testdata/independent"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/email"
	factorhttp "github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/http"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/mailcopy"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/proof"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/mongo/model"
	"github.com/reina0721/dokidoki/backend/extensions/domains/identity/verification/internal/store/mongo/testdata/verificationtest"
	"github.com/reina0721/dokidoki/backend/kernel/host"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/mongoadapters"
	"github.com/reina0721/dokidoki/backend/tests/compat/testdata/wiretest"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const statementCollection = "verification-delivery-statements"

type receiptRoutes map[string]http.Handler

func (r receiptRoutes) AddRoute(v transport.Route) error { r[v.Path] = v.Handle; return nil }

type receiptCookies struct{ factorhttp.CookieValues }

func (c receiptCookies) Read(*http.Request) factorhttp.CookieValues { return c.CookieValues }

type receiptMail func(context.Context, string, string, string) error

func (f receiptMail) SendVerification(ctx context.Context, to, subject, body string) error {
	return f(ctx, to, subject, body)
}

type stagedMail struct {
	old    receiptMail
	result func(context.Context, string, string, string) (string, error)
}

func (m stagedMail) SendVerification(ctx context.Context, to, subject, body string) error {
	return m.old(ctx, to, subject, body)
}
func (m stagedMail) SendVerificationResult(ctx context.Context, to, subject, body string) (string, error) {
	return m.result(ctx, to, subject, body)
}

type receiptClock func() time.Time

func (c receiptClock) Now() time.Time { return c() }

type unitSink struct{ unit host.Unit }

func (s *unitSink) Add(u host.Unit) error { s.unit = u; return nil }
func (f receiptMail) SendVerificationResult(ctx context.Context, to, subject, body string) (string, error) {
	if err := f(ctx, to, subject, body); err != nil {
		return "unknown", err
	}
	return "accepted", nil
}

type receiptFixture struct {
	db     *mongo.Database
	routes receiptRoutes
	millis atomic.Int64
	proof  api.Proofs
}

func newReceiptFixture(t *testing.T, reliable bool, mailer interface {
	api.Mailer
	api.ClassifiedMailer
}) *receiptFixture {
	t.Helper()
	_, db := mongotest.MongoDatabase(t, 0)
	f := &receiptFixture{db: db, routes: receiptRoutes{}}
	adapter := mongoadapters.ForDatabase(db)
	if err := store.EnsureUserFactorIndexes(t.Context(), db, adapter); err != nil {
		t.Fatal(err)
	}
	account := &verificationtest.Account{UUID: "bound-owner", Token: "verified-session", Email: "bound@example.test", Method: "email"}
	repo, err := BindFactorStorage(FactorStorageInputs{Database: adapter, Transactions: adapter, Boundary: independent.Boundary{Transactor: adapter}, Factors: account})
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := verification.BindRuntimeClock(verification.RuntimeInputs{Repository: repo, Clock: receiptClock(func() time.Time { return time.UnixMilli(f.millis.Load()).UTC() })})
	if err != nil {
		t.Fatal(err)
	}
	f.millis.Store(time.Date(2026, 6, 17, 12, 0, 0, 0, time.UTC).UnixMilli())
	f.proof, err = verification.RegisterProof(runtime)
	if err != nil {
		t.Fatal(err)
	}
	var next atomic.Uint64
	gen := entropy.GenerateFunc(func(string, int) (string, error) { return fmt.Sprintf("%06d", next.Add(1)), nil })
	cookies := receiptCookies{factorhttp.CookieValues{UUID: account.UUID, Token: account.Token}}
	if !reliable {
		// Retain the previous release's unclassified sender as an independent wire oracle.
		service := proof.New(repo, verification.Settings{})
		service.Now = func() time.Time { return time.UnixMilli(f.millis.Load()).UTC() }
		legacy := &email.Sender{Random: gen, Service: service, Challenges: repo, Templates: mailcopy.New(), Mailer: mailer}
		if err := factorhttp.Add(f.routes, wiretest.JSON(t), cookies, f.proof, nil, legacy); err != nil {
			t.Fatal(err)
		}
		return f
	}
	units := new(unitSink)
	templates, err := verification.BindTemplates(verification.TemplateInputs{Units: units})
	if err != nil {
		t.Fatal(err)
	}
	if err := units.unit.Init(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	storage, err := BindDeliveryStore(MailStorageInputs{Database: adapter, Boundary: independent.Boundary{Transactor: adapter}})
	if err != nil {
		t.Fatal(err)
	}
	sender, err := verification.BindMailSender(verification.MailInputs{Units: units, Runtime: runtime, Templates: templates, Mailer: mailer, Storage: storage})
	if err != nil {
		t.Fatal(err)
	}
	if err := units.unit.Init(t.Context(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := verification.BindHTTPSources(verification.HTTPInputs{
		Routes:  f.routes,
		Runtime: runtime,
		Sender:  sender,
		JSON:    wiretest.JSON(t),
		Cookies: cookies,
		Random:  gen,
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *receiptFixture) post(ctx context.Context, bound bool, body string) *httptest.ResponseRecorder {
	path := "/user/sendGeneralEmailVerificationCode"
	if bound {
		path = "/user/sendGeneral2FAEmailVerificationCode"
	}
	req := httptest.NewRequestWithContext(ctx, "POST", path, strings.NewReader(body))
	w := httptest.NewRecorder()
	f.routes[path].ServeHTTP(w, req)
	return w
}

const verificationBody = `{"email":"wire@example.test","exclusiveBusinessName":"login","clientLanguage":"en"}`

func requireMailWire(t *testing.T, w *httptest.ResponseRecorder, bound, success, cooling bool, message string) {
	t.Helper()
	prefix := "发送通用邮箱验证码"
	extra := ""
	if bound {
		prefix = "发送通用 2FA 邮箱验证码"
		extra = `,"isUsingOtherVerificationMethodOtherThanEmail":false`
	}
	want := fmt.Sprintf(`{"success":%t,"message":%q%s,"isCoolingDown":%t,"isMaxDailyCreateAttempts":false,"isMaxDailyVerifierAttempts":false}`, success, prefix+message, extra, cooling)
	if w.Code != http.StatusOK || w.Body.String() != want+"\n" {
		t.Errorf("response status=%d body=%s want=%s", w.Code, w.Body, want)
	}
}

func requireReceiptCount(t *testing.T, db *mongo.Database, coll string, filter bson.M, want int64) {
	t.Helper()
	n, err := db.Collection(coll).CountDocuments(t.Context(), filter)
	if err != nil || n != want {
		t.Errorf("collection %s count=%d want=%d err=%v", coll, n, want, err)
	}
}

func TestDeliveryStatementsPreserveBothMailRoutes(t *testing.T) {
	for _, reliable := range []bool{false, true} {
		t.Run(fmt.Sprintf("reliable=%t", reliable), func(t *testing.T) {
			var f *receiptFixture
			var outcome, kind, coll, recipient string
			var result error
			var oldCalls, newCalls int
			check := func(_ context.Context, to, subject, body string) error {
				t.Helper()
				if to != recipient || !strings.HasPrefix(subject, "DokiDoki") {
					t.Error("unexpected recipient or subject")
				}
				var reserved struct {
					Code string `bson:"verificationCode"`
				}
				if err := f.db.Collection(coll).FindOne(t.Context(), bson.M{"used": false}).Decode(&reserved); err != nil || len(reserved.Code) != 6 || !strings.Contains(body, ">"+reserved.Code+"<") {
					t.Error("delivery did not see its committed challenge and rendered code", err)
				}
				if reliable {
					requireReceiptCount(t, f.db, statementCollection, bson.M{"kind": kind, "outcome": "reserved", "restoration": "pending"}, 1)
				}
				return result
			}
			mailer := stagedMail{old: func(c context.Context, to, sub, body string) error { oldCalls++; return check(c, to, sub, body) }, result: func(c context.Context, to, sub, body string) (string, error) {
				newCalls++
				return outcome, check(c, to, sub, body)
			}}
			f = newReceiptFixture(t, reliable, mailer)
			for _, bound := range []bool{false, true} {
				kind, coll, recipient = "general", "general-email-verification-codes", "wire@example.test"
				if bound {
					kind, coll, recipient = "factor", "general-2fa-email-verification-codes", "bound@example.test"
				}
				for _, state := range []string{"pre_send", "rejected", "unknown", "accepted"} {
					outcome, result = state, errors.New("local synthetic failure")
					if state == "accepted" {
						result = nil
					}
					success := result == nil
					want := "失败，邮件发送失败"
					restoration := "restored"
					if success {
						want = "成功"
						restoration = "none"
					}
					before := oldCalls + newCalls
					requireMailWire(t, f.post(t.Context(), bound, verificationBody), bound, success, false, want)
					if oldCalls+newCalls != before+1 || reliable && oldCalls != 0 || !reliable && newCalls != 0 {
						t.Fatal("wrong SMTP method or count")
					}
					if reliable {
						requireReceiptCount(t, f.db, statementCollection, bson.M{"kind": kind, "outcome": state, "restoration": restoration, "open": state == "unknown"}, 1)
					}
					var challenges int64
					if success {
						challenges = 1
					}
					requireReceiptCount(t, f.db, coll, bson.M{"used": false, "totalCreateTimesToday": 1}, challenges)
				}
				before := oldCalls + newCalls
				requireMailWire(t, f.post(t.Context(), bound, verificationBody), bound, false, true, "失败，操作过于频繁，请稍后再试")
				requireMailWire(t, f.post(t.Context(), bound, `{"email":"wire@example.test","exclusiveBusinessName":"login","mailTemplate":"unavailable"}`), bound, false, false, "失败，获取邮件模板失败")
				if before != oldCalls+newCalls {
					t.Fatal("cooldown or missing template sent mail")
				}
				if reliable {
					requireReceiptCount(t, f.db, statementCollection, bson.M{"kind": kind}, 4)
				}
			}
			if !reliable {
				names, err := f.db.ListCollectionNames(t.Context(), bson.M{"name": statementCollection})
				if err != nil || len(names) != 0 {
					t.Fatal("old binding created a delivery store", err)
				}
			}
		})
	}
}

func TestDeliveryStatementOldSenderCannotUndoNewGeneration(t *testing.T) {
	firstStarted, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	var f *receiptFixture
	mailer := receiptMail(func(ctx context.Context, _, _, body string) error {
		switch calls.Add(1) {
		case 1:
			close(firstStarted)
			select {
			case <-release:
			case <-t.Context().Done():
				return t.Context().Err()
			}
			return context.Canceled
		case 2:
			if !strings.Contains(body, ">000002<") {
				t.Error("second generation rendered a different code")
			}
			return nil
		default:
			return errors.New("duplicate call")
		}
	})
	f = newReceiptFixture(t, true, mailer)
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reply := make(chan *httptest.ResponseRecorder, 1)
	go func() { reply <- f.post(ctx, false, verificationBody) }()
	select {
	case <-firstStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("first send did not reach SMTP")
	}
	requireReceiptCount(t, f.db, statementCollection, bson.M{"outcome": "reserved"}, 1)
	cancel()
	f.millis.Add(time.Minute.Milliseconds())
	requireMailWire(t, f.post(t.Context(), false, verificationBody), false, true, false, "成功")
	close(release)
	released = true
	select {
	case w := <-reply:
		requireMailWire(t, w, false, false, false, "失败，邮件发送失败")
	case <-time.After(8 * time.Second):
		t.Fatal("canceled sender did not complete")
	}
	requireReceiptCount(t, f.db, statementCollection, bson.M{"outcome": "accepted", "restoration": "none"}, 1)
	requireReceiptCount(t, f.db, statementCollection, bson.M{"outcome": "unknown", "restoration": "superseded"}, 1)
	requireReceiptCount(t, f.db, "general-email-verification-codes", bson.M{"verificationCode": "000002", "used": false, "totalCreateTimesToday": 2}, 1)
	if calls.Load() != 2 {
		t.Fatal("superseded request triggered another delivery")
	}
}

func setReceiptValidator(t *testing.T, db *mongo.Database, collection string, validator bson.M) {
	t.Helper()
	cmd := bson.D{{Key: "collMod", Value: collection}, {Key: "validator", Value: validator}}
	if err := db.RunCommand(t.Context(), cmd).Err(); err != nil {
		t.Fatal(err)
	}
}

func TestStatementWriteFailurePreservesLiveReturnAndCompensation(t *testing.T) {
	var accepted bool
	calls := 0
	mailer := receiptMail(func(context.Context, string, string, string) error {
		calls++
		if !accepted {
			return errors.New("unclassified rejection")
		}
		return nil
	})
	f := newReceiptFixture(t, true, mailer)
	// Only the reserved fact can be written. Both final projections fail in
	// Mongo, exactly as they can when the serving role loses update privileges.
	setReceiptValidator(t, f.db, statementCollection, bson.M{"outcome": "reserved"})
	requireMailWire(t, f.post(t.Context(), false, verificationBody), false, false, false, "失败，邮件发送失败")
	requireReceiptCount(t, f.db, "general-email-verification-codes", bson.M{}, 0)
	accepted = true
	requireMailWire(t, f.post(t.Context(), false, verificationBody), false, true, false, "成功")
	requireReceiptCount(t, f.db, "general-email-verification-codes", bson.M{"used": false, "totalCreateTimesToday": 1}, 1)
	requireReceiptCount(t, f.db, statementCollection, bson.M{"outcome": "reserved", "restoration": "pending", "open": true}, 2)
	if calls != 2 {
		t.Fatal("failed journal writes repeated delivery")
	}
}

func TestDeliveryAndRestorationFailureRetainDistinctWireMessage(t *testing.T) {
	var f *receiptFixture
	calls := 0
	mailer := stagedMail{
		old: func(context.Context, string, string, string) error { t.Fatal("called both SMTP ports"); return nil },
		result: func(context.Context, string, string, string) (string, error) {
			calls++
			if calls == 1 {
				return "accepted", nil
			}
			// New generation was valid at commit. Restoring the old BSON now
			// provably fails, rather than returning a harmless CAS miss.
			setReceiptValidator(t, f.db, "general-email-verification-codes", bson.M{"verificationCode": bson.M{"$ne": "000001"}})
			return "rejected", errors.New("synthetic relay refusal")
		},
	}
	f = newReceiptFixture(t, true, mailer)
	requireMailWire(t, f.post(t.Context(), false, verificationBody), false, true, false, "成功")
	f.millis.Add(time.Minute.Milliseconds())
	requireMailWire(t, f.post(t.Context(), false, verificationBody), false, false, false, "失败，邮件发送和状态恢复失败")
	requireReceiptCount(t, f.db, statementCollection, bson.M{"outcome": "rejected", "restoration": "failed", "open": true}, 1)
	requireReceiptCount(t, f.db, "general-email-verification-codes", bson.M{"verificationCode": "000002", "totalCreateTimesToday": 2}, 1)
	if calls != 2 {
		t.Fatal("restore failure triggered another delivery")
	}
}

func TestDeliveryStatementReservationFailureDoesNotSend(t *testing.T) {
	calls := 0
	f := newReceiptFixture(t, true, receiptMail(func(context.Context, string, string, string) error { calls++; return nil }))
	setReceiptValidator(t, f.db, statementCollection, bson.M{"outcome": "accepted"})
	for _, bound := range []bool{false, true} {
		requireMailWire(t, f.post(t.Context(), bound, verificationBody), bound, false, false, "失败，存储验证码失败")
	}
	for _, coll := range []string{"general-email-verification-codes", "general-2fa-email-verification-codes", statementCollection} {
		requireReceiptCount(t, f.db, coll, bson.M{}, 0)
	}
	if calls != 0 {
		t.Fatal("mail escaped an aborted reservation")
	}
}

func TestReliableMailRejectsUncommittedCallerTransaction(t *testing.T) {
	calls := 0
	f := newReceiptFixture(t, true, receiptMail(func(context.Context, string, string, string) error { calls++; return nil }))
	adapter := mongoadapters.ForDatabase(f.db)
	for _, bound := range []bool{false, true} {
		err := adapter.Within(t.Context(), func(tx context.Context) error {
			requireMailWire(t, f.post(tx, bound, verificationBody), bound, false, false, "失败，存储验证码失败")
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, coll := range []string{"general-email-verification-codes", "general-2fa-email-verification-codes", statementCollection} {
		requireReceiptCount(t, f.db, coll, bson.M{}, 0)
	}
	if calls != 0 {
		t.Fatal("mail escaped the calling transaction")
	}
}

func TestUnrecognizedSenderStageBecomesUnknown(t *testing.T) {
	calls := 0
	mailer := stagedMail{old: func(context.Context, string, string, string) error {
		t.Fatal("fallback doubled the delivery")
		return nil
	}, result: func(context.Context, string, string, string) (string, error) {
		calls++
		return "untrusted-result-value", errors.New("untrusted response")
	}}
	f := newReceiptFixture(t, true, mailer)
	requireMailWire(t, f.post(t.Context(), false, verificationBody), false, false, false, "失败，邮件发送失败")
	requireReceiptCount(t, f.db, statementCollection, bson.M{"outcome": "unknown", "restoration": "restored", "open": true}, 1)
	if calls != 1 {
		t.Fatal("unexpected delivery count")
	}
}

// Each live sender restores its own before-image. If A fails after B's
// reservation, and B subsequently fails, that before-image is A.
func TestTwoLiveMailFailuresRestoreSecondReservationsBeforeImage(t *testing.T) {
	for _, reliable := range []bool{false, true} {
		t.Run(fmt.Sprintf("reliable=%t", reliable), func(t *testing.T) {
			var calls atomic.Int32
			entered := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
			release := [2]chan struct{}{make(chan struct{}), make(chan struct{})}
			results := [2]chan *httptest.ResponseRecorder{make(chan *httptest.ResponseRecorder, 1), make(chan *httptest.ResponseRecorder, 1)}
			mailer := receiptMail(func(ctx context.Context, _, _, _ string) error {
				i := int(calls.Add(1)) - 1
				close(entered[i])
				select {
				case <-release[i]:
				case <-ctx.Done():
				}
				return errors.New("unsuccessful delivery")
			})
			f := newReceiptFixture(t, reliable, mailer)
			at := f.millis.Load()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			for i := range 2 {
				go func() { results[i] <- f.post(ctx, false, verificationBody) }()
				select {
				case <-entered[i]:
				case <-time.After(5 * time.Second):
					t.Fatal("send did not start")
				}
				f.millis.Add(time.Minute.Milliseconds())
			}
			for i := range 2 {
				close(release[i])
				select {
				case w := <-results[i]:
					requireMailWire(t, w, false, false, false, "失败，邮件发送失败")
				case <-time.After(5 * time.Second):
					t.Fatal("no synchronous failure")
				}
			}
			requireReceiptCount(t, f.db, "general-email-verification-codes", bson.M{"verificationCode": "000001", "verificationCreatedDate": at, "used": false, "totalCreateTimesToday": 1, "totalVerifierTimesToday": 0}, 1)
			if reliable {
				for _, r := range []string{"superseded", "restored"} {
					requireReceiptCount(t, f.db, statementCollection, bson.M{"outcome": "unknown", "restoration": r}, 1)
				}
			}
			if calls.Load() != 2 || f.proof.VerifyEmail(t.Context(), "wire@example.test", "000001", "login") != nil || f.proof.VerifyEmail(t.Context(), "wire@example.test", "000001", "login") == nil {
				t.Fatal("original generation did not retain its validity and one-use semantics")
			}
		})
	}
}

// Send the real verification handlers and product codec through an HTTPS listener.
// The test account and delivery endpoint are local, and challenges commit in Mongo.
func TestNeutralityIdentityMailWire(t *testing.T) {
	var calls atomic.Int32
	f := newReceiptFixture(t, true, receiptMail(func(context.Context, string, string, string) error {
		calls.Add(1)
		return nil
	}))
	mux := http.NewServeMux()
	for path, route := range f.routes {
		mux.Handle(path, route)
	}
	server := httptest.NewTLSServer(mux)
	defer server.Close()
	for _, tc := range []struct{ path, collection, message, extra, kind string }{
		{"/user/sendGeneralEmailVerificationCode", "general-email-verification-codes", "发送通用邮箱验证码", "", "general"},
		{"/user/sendGeneral2FAEmailVerificationCode", "general-2fa-email-verification-codes", "发送通用 2FA 邮箱验证码", `,"isUsingOtherVerificationMethodOtherThanEmail":false`, "factor"},
	} {
		for _, first := range []bool{true, false} {
			req, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+tc.path, strings.NewReader(verificationBody))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			res, err := server.Client().Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			message := tc.message + "成功"
			if !first {
				message = tc.message + "失败，操作过于频繁，请稍后再试"
			}
			want := fmt.Sprintf(`{"success":%t,"message":%q%s,"isCoolingDown":%t,"isMaxDailyCreateAttempts":false,"isMaxDailyVerifierAttempts":false}`, first, message, tc.extra, !first) + "\n"
			if _, err := http.ParseTime(res.Header.Get("Date")); err != nil || len(res.Header.Values("Date")) != 1 {
				t.Fatal("invalid HTTP date")
			}
			res.Header.Del("Date")
			wantHeaders := http.Header{"Content-Type": {"application/json; charset=utf-8"}, "Cache-Control": {"no-store"}, "Content-Length": {strconv.Itoa(len(want))}}
			if res.StatusCode != 200 || string(body) != want || !reflect.DeepEqual(res.Header, wantHeaders) {
				t.Fatalf("%s: status %d entity %q", tc.path, res.StatusCode, body)
			}
			requireReceiptCount(t, f.db, tc.collection, bson.M{"used": false, "totalCreateTimesToday": 1}, 1)
			requireReceiptCount(t, f.db, statementCollection, bson.M{"kind": tc.kind, "outcome": "accepted", "restoration": "none"}, 1)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("got %d deliveries", calls.Load())
	}
}
