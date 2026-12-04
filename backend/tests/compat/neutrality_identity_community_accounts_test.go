package compat_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

func (s communitySite) set(t *testing.T, collection string, match, fields bson.M) {
	t.Helper()
	res, err := s.db.Collection(collection).UpdateOne(t.Context(), match, bson.M{"$set": fields})
	if err != nil || res.MatchedCount != 1 {
		t.Fatalf("prepare %s fields: %v", collection, err)
	}
}

func TestNeutralityIdentityProfilesWire(t *testing.T) {
	s := newCommunitySite(t, nil, "/user/update/info", "/user/adminRotationAllUserDataBootstrapHintController")
	alice := bson.M{"UUID": "alice"}
	s.set(t, "user-auths", alice, bson.M{"userDataBootstrapHint": "old-hint"})
	insertContentRow(t, t.Context(), s.db, "user-settings", bson.M{"_id": "settings-alice", "UUID": "alice", "uid": 1, "themeType": "dark", "showCssDoodle": true})
	s.check(t, "GET", "/user/checkUsername?username=ReservedName", "", "", `{"success":true,"message":"用户名可用","isAvailableUsername":true}`)
	s.check(t, "GET", "/user/info?uid=2", "", neutralityOwner, `{"success":true,"message":"获取用户信息成功","result":{"_id":"profile-bob","isFollowing":false,"isSelf":false,"roles":["member"],"username":"bob"},"isBlocked":false,"isBlockedByOther":false,"isHidden":false}`)
	const boot = "/user/getUserBootstrapDataByHintController"
	const hint = `{"uid":1,"userDataBootstrapHint":"old-hint"}`
	s.check(t, "POST", boot, hint, "", `{"success":true,"message":"获取用户信息成功","result":{"_id":"account-alice","roles":["member"],"themeType":"dark","uid":1,"userDataBootstrapHint":"old-hint","username":"alice","uuid":"alice"}}`)
	s.check(t, "POST", "/user/settings", "{}", neutralityOwner, `{"success":true,"message":"获取用户设置成功！","userSettings":{"_id":"settings-alice","showCssDoodle":true,"themeType":"dark","uid":1}}`)
	s.check(t, "POST", "/user/settings/update", `{"themeType":{}}`, neutralityOwner, `{"success":false,"message":"更新或创建用户设置失败，必要的数据为空或关联平台信息出错"}`)
	raw := s.read(t, "POST", "/user/settings/update", `{"themeType":"light","enableCookie":false}`, neutralityOwner)
	var settings struct {
		Edited int64 `bson:"editDateTime"`
	}
	s.row(t, "user-settings", bson.M{"UUID": "alice", "themeType": "light", "enableCookie": false}, &settings)
	if settings.Edited <= 0 {
		t.Fatal("settings edit time missing")
	}
	checkAdminEntity(t, raw, fmt.Sprintf(`{"success":true,"message":"更新或创建用户设置成功","userSettings":{"editDateTime":%d,"enableCookie":false,"themeType":"light"}}`, settings.Edited))
	s.check(t, "POST", "/user/update/info", `{"username":"bob"}`, neutralityOwner, `{"success":false,"message":"更新用户信息失败，用户重名"}`)
	raw = s.read(t, "POST", "/user/update/info", `{"username":"  Renamed  "}`, neutralityOwner)
	var profile struct {
		Edited int64 `bson:"editDateTime"`
	}
	s.row(t, "user-infos", bson.M{"UUID": "alice", "username": "Renamed", "editOperatorUUID": "alice", "isUpdatedAfterReview": true}, &profile)
	checkAdminEntity(t, raw, fmt.Sprintf(`{"success":true,"message":"更新用户信息成功","result":{"UUID":"alice","_id":"profile-alice","editDateTime":%d,"editOperatorUUID":"alice","isUpdatedAfterReview":true,"uid":1,"username":"Renamed"}}`, profile.Edited))
	s.check(t, "POST", "/user/adminRotationAllUserDataBootstrapHintController", "", neutralityOwner, `{"success":true,"message":"userDataBootstrapHint 轮换完成，一共轮换了 2 条用户数据"}`)
	s.check(t, "POST", boot, hint, "", `{"success":false,"message":"根据 uid 和标识获取用户初始化数据失败，用户的 userDataBootstrapHint 校验未通过，非法用户！"}`)
	for _, name := range []string{"alice", "bob"} {
		var row struct {
			Hint string `bson:"userDataBootstrapHint"`
		}
		s.row(t, "user-auths", bson.M{"UUID": name}, &row)
		if len(row.Hint) != 64 {
			t.Fatal("rotation did not update both accounts")
		}
	}
}

func TestNeutralityIdentityInvitationsWire(t *testing.T) {
	const lookup = "/user/getUserByInvitationCode"
	s := newCommunitySite(t, nil, lookup)
	s.set(t, "user-auths", bson.M{"UUID": "alice"}, bson.M{"userCreateDateTime": int64(1)})
	raw := s.read(t, "POST", "/user/createInvitationCode", "", neutralityOwner)
	var code struct {
		Code      string `bson:"invitationCode"`
		Generated int64  `bson:"generationDateTime"`
		Created   int64  `bson:"createDateTime"`
		Edited    int64  `bson:"editDateTime"`
	}
	s.row(t, "user-invitation-codes", bson.M{"creatorUid": 1, "creatorUUID": "alice"}, &code)
	if !regexp.MustCompile(`^KIRA-[0-9A-Z]{4}-[0-9A-Z]{4}$`).MatchString(code.Code) || code.Generated <= 0 || code.Created != code.Generated || code.Edited != code.Created {
		t.Fatal("invalid issued invitation")
	}
	want := fmt.Sprintf(`{"success":true,"message":"生成邀请码成功","isCoolingDown":false,"invitationCodeResult":{"creatorUUID":"alice","creatorUid":1,"invitationCode":"%s","generationDateTime":%d,"isPending":false,"disabled":false,"createDateTime":%d,"editDateTime":%d}}`, code.Code, code.Generated, code.Created, code.Edited)
	if raw != want+"\n" {
		t.Fatal("issued invitation entity differs from committed fields")
	}
	s.check(t, "POST", "/user/createInvitationCode", "", neutralityOwner, `{"success":true,"message":"生成邀请码失败，未超出邀请码生成期限，正在冷却中","isCoolingDown":true}`)
	countContentRows(t, t.Context(), s.db, "user-invitation-codes", bson.M{"creatorUid": 1}, 1)
	body := fmt.Sprintf(`{"invitationCode":"%s"}`, code.Code)
	s.check(t, "POST", "/user/checkInvitationCode", body, "", `{"success":true,"message":"邀请码检查通过","isAvailableInvitationCode":true}`)
	path := lookup + "?invitationCode=" + code.Code
	s.check(t, "GET", path, "", neutralityOwner, `{"success":false,"message":"管理员以邀请码查询用户失败，邀请码不可用","userInfoResult":{}}`)
	s.set(t, "user-invitation-codes", bson.M{"invitationCode": code.Code}, bson.M{"assignee": 2, "assigneeUUID": "bob"})
	s.check(t, "GET", path, "", neutralityOwner, `{"success":true,"message":"管理员以邀请码查询用户成功","userInfoResult":{"uid":2,"uuid":"bob"}}`)
	s.check(t, "POST", "/user/checkInvitationCode", body, "", `{"success":true,"message":"邀请码检查未通过","isAvailableInvitationCode":false}`)
}

func seedNeutralityProof(t *testing.T, s communitySite, collection string, selector bson.M, purpose, code string) {
	t.Helper()
	row := bson.M{"verificationCode": code, "exclusive": purpose, "verificationCreatedDate": time.Now().UnixMilli(), "used": false, "totalVerifierTimesToday": 0, "totalCreateTimesToday": 1}
	for k, v := range selector {
		row[k] = v
	}
	if email, ok := selector["emailLowerCase"]; ok {
		row["email"] = email
	}
	// A consumed proof can be replaced by a new proof for a different operation.
	if _, err := s.db.Collection(collection).ReplaceOne(t.Context(), selector, row, options.Replace().SetUpsert(true)); err != nil {
		t.Fatal(err)
	}
}

func seedNeutralityPassword(t *testing.T, s communitySite, method string) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("first"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	s.set(t, "user-auths", bson.M{"UUID": "alice"}, bson.M{"passwordHashHash": string(hash), "authenticatorType": method})
}

func TestNeutralityIdentityCredentialsWire(t *testing.T) {
	s := newCommunitySite(t, nil)
	seedNeutralityPassword(t, s, "email")
	const general = "general-email-verification-codes"
	const bound = "general-2fa-email-verification-codes"
	uuid := bson.M{"uuid": "alice"}
	mail := bson.M{"emailLowerCase": "changed@example.test"}
	seedNeutralityProof(t, s, bound, uuid, "update-email", "111111")
	seedNeutralityProof(t, s, general, mail, "update-email", "222222")
	const updateEmail = `{"oldEmail":"alice@example.test","newEmail":"changed@example.test","passwordHash":"first","changeEmailVerificationCode":"111111","changeEmailNewEmailVerificationCode":"222222"}`
	got := requestContent(t, s.site, "POST", "/user/update/email", updateEmail, neutralityOwner, contentOrigin, nil)
	checkAdminEntity(t, got.body, `{"success":true,"message":"用户邮箱更新成功"}`)
	h := got.header
	set := h.Values("Set-Cookie")
	if len(set) != 1 {
		t.Fatal("expected one email refresh cookie")
	}
	cookie, err := http.ParseSetCookie(set[0])
	if err != nil {
		t.Fatal("invalid email refresh cookie")
	}
	date, err := http.ParseTime(h.Get("Date"))
	if err != nil || cookie.Expires.Sub(date) < 365*24*time.Hour-3*time.Second || cookie.Expires.Sub(date) > 365*24*time.Hour+3*time.Second {
		t.Fatal("incorrect email cookie lifetime")
	}
	checkNeutralityIdentityHeaders(t, got, []string{"email=changed@example.test; Path=/; Expires=" + cookie.Expires.UTC().Format(http.TimeFormat) + "; Max-Age=31536000; HttpOnly; Secure; SameSite=Strict"})
	countContentRows(t, t.Context(), s.db, "user-auths", bson.M{"UUID": "alice", "email": "changed@example.test", "emailLowerCase": "changed@example.test"}, 1)
	for _, coll := range []string{general, bound} {
		countContentRows(t, t.Context(), s.db, coll, bson.M{"used": true, "exclusive": "update-email"}, 1)
	}
	seedNeutralityProof(t, s, bound, uuid, "update-password", "333333")
	const change = `{"oldPasswordHash":"first","newPasswordHash":"next","verificationCode":"333333"}`
	s.check(t, "POST", "/user/update/password", change, neutralityOwner, `{"success":true,"message":"密码已更新！"}`)
	s.check(t, "GET", "/user/check", "", neutralityOwner, `{"success":false,"message":"用户校验失败！非法用户！","userTokenOk":false}`)
	var state struct {
		Pass  string `bson:"passwordHashHash"`
		Token string `bson:"token"`
	}
	s.row(t, "user-auths", bson.M{"UUID": "alice"}, &state)
	if state.Token == "active-alice" || state.Token == "" || bcrypt.CompareHashAndPassword([]byte(state.Pass), []byte("next")) != nil {
		t.Fatal("password rotation did not commit")
	}
	previous := state.Token
	seedNeutralityProof(t, s, general, mail, "forgot-password", "444444")
	s.check(t, "POST", "/user/forgot/password", `{"email":"changed@example.test","newPasswordHash":"last","verificationCode":"444444"}`, "", `{"success":true,"message":"找回密码成功，密码已更新！"}`)
	s.row(t, "user-auths", bson.M{"UUID": "alice"}, &state)
	if state.Token == previous || state.Token == "" || bcrypt.CompareHashAndPassword([]byte(state.Pass), []byte("last")) != nil {
		t.Fatal("password recovery did not commit")
	}
}

func TestNeutralityIdentityFactorsWire(t *testing.T) {
	s := newCommunitySite(t, nil)
	seedNeutralityPassword(t, s, "none")
	s.check(t, "POST", "/user/createEmailAuthenticator", "{}", neutralityOwner, `{"success":true,"message":"创建 Email 身份验证器成功","isExists":false,"result":{"email":"alice@example.test","emailLowerCase":"alice@example.test"}}`)
	s.check(t, "GET", "/user/checkUserHave2FAByEmail?email=alice%40example.test", "", "", `{"success":true,"message":"用户已开启 Email 2FA","have2FA":true,"type":"email"}`)
	seedNeutralityProof(t, s, "general-2fa-email-verification-codes", bson.M{"uuid": "alice"}, "delete-email-2fa", "111111")
	s.check(t, "DELETE", "/user/deleteUserEmailAuthenticator", `{"passwordHash":"first","verificationCode":"111111"}`, neutralityOwner, `{"success":true,"message":"用户删除 Email 2FA 成功"}`)
	countContentRows(t, t.Context(), s.db, "user-auths", bson.M{"UUID": "alice", "authenticatorType": "none"}, 1)
	raw := s.read(t, "POST", "/user/createTotpAuthenticator", "{}", neutralityOwner)
	type device struct {
		URI      string   `bson:"otpAuth"`
		Secret   string   `bson:"secret"`
		Backups  []string `bson:"backupCodeHash"`
		Recovery string   `bson:"recoveryCodeHash"`
	}
	var row device
	s.row(t, "user-totp-authenticators", bson.M{"UUID": "alice", "enabled": false}, &row)
	if !strings.HasPrefix(row.URI, "otpauth://totp/") || row.Secret == "" {
		t.Fatal("missing persisted pending device")
	}
	// The encoder escapes ampersands in URLs. Resolve the value from committed
	// storage so the expected entity does not use the endpoint's projection.
	uri, err := json.Marshal(row.URI)
	if err != nil {
		t.Fatal(err)
	}
	if raw != `{"success":true,"message":"创建 TOTP 身份验证器成功","isExists":false,"result":{"otpAuth":`+string(uri)+`}}`+"\n" {
		t.Fatal("unexpected pending TOTP entity")
	}
	code, err := totp.GenerateCode(row.Secret, time.Now())
	if err != nil {
		t.Fatal("bad pending TOTP secret")
	}
	raw = s.read(t, "POST", "/user/confirmUserTotpAuthenticator", `{"otpAuth":`+string(uri)+`,"clientOtp":`+strconv.Quote(code)+`}`, neutralityOwner)
	// Secrets are only persisted as one-way hashes. Verify the dynamic fields
	// against those hashes before composing the independently ordered entity.
	var credentials struct {
		Result struct {
			Backup   []string `json:"backupCode"`
			Recovery string   `json:"recoveryCode"`
		}
	}
	s.row(t, "user-totp-authenticators", bson.M{"UUID": "alice", "enabled": true}, &row)
	if err := json.Unmarshal([]byte(raw), &credentials); err != nil {
		t.Fatal("malformed confirmation")
	}
	backup, recovery := credentials.Result.Backup, credentials.Result.Recovery
	if len(backup) != 5 || len(row.Backups) != 5 || len(recovery) != 24 || bcrypt.CompareHashAndPassword([]byte(row.Recovery), []byte(recovery)) != nil {
		t.Fatal("committed recovery credentials differ")
	}
	for i, code := range backup {
		if len(code) != 6 || slices.Contains(backup[:i], code) || bcrypt.CompareHashAndPassword([]byte(row.Backups[i]), []byte(code)) != nil {
			t.Fatal("committed backup credential differs")
		}
	}
	encoded, err := json.Marshal(backup)
	if err != nil {
		t.Fatal(err)
	}
	if raw != `{"success":true,"message":"已绑定 TOTP 设备","result":{"backupCode":`+string(encoded)+`,"recoveryCode":`+strconv.Quote(recovery)+`}}`+"\n" {
		t.Fatal("unexpected enabled device entity")
	}
	const remove = "/user/deleteTotpAuthenticatorByTotpVerificationCodeController"
	s.check(t, "DELETE", remove, `{"clientOtp":`+strconv.Quote(backup[0])+`,"passwordHash":"first"}`, neutralityOwner, `{"success":true,"message":"删除 TOTP 身份验证器成功"}`)
	countContentRows(t, t.Context(), s.db, "user-totp-authenticators", bson.M{"UUID": "alice"}, 0)
	countContentRows(t, t.Context(), s.db, "user-auths", bson.M{"UUID": "alice", "authenticatorType": "none"}, 1)
	s.check(t, "DELETE", remove, `{"clientOtp":`+strconv.Quote(backup[0])+`,"passwordHash":"first"}`, neutralityOwner, `{"success":false,"message":"已登录用户通过密码和 TOTP 验证码删除身份验证器失败，当前身份验证方式不匹配"}`)
}
