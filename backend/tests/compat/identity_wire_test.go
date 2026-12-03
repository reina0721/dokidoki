package compat_test

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/tests/compat/fixtures"
	"github.com/reina0721/dokidoki/backend/tests/compat/testsupport"
	"github.com/reina0721/dokidoki/backend/tests/support/mongotest"
	"go.mongodb.org/mongo-driver/v2/bson"
	"golang.org/x/crypto/bcrypt"
)

// Expected entities are literals independent of the handlers, codec, and catalog.
// Empty cacheControl requires the header to be absent, not an empty header value.
type identityWire struct {
	method, path, payload, cookies  string
	status                          int
	contentType, cacheControl, body string
}

func TestRegistrationWireCredentialsMatchStoredAccount(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	site := fixtures.Start(t, "dev", db)
	const invite = "KIRA-R111-W222"
	const email = "wire-register@example.test"
	if _, err := db.Collection("user-invitation-codes").InsertOne(ctx, bson.M{"invitationCode": invite, "creatorUid": int64(0), "disabled": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("general-email-verification-codes").InsertOne(ctx, bson.M{"emailLowerCase": email, "email": email, "exclusive": "registration", "verificationCode": "123456", "verificationCreatedDate": time.Now().UnixMilli(), "used": false, "totalVerifierTimesToday": 0, "totalCreateTimesToday": 1}); err != nil {
		t.Fatal(err)
	}
	input := `{"email":"wire-register@example.test","username":"wirereg","verificationCode":"123456","passwordHash":"fixture-password","invitationCode":"KIRA-R111-W222"}`
	status, h, entity, err := testsupport.RequestWithHeaders(ctx, site.Client(), site.URL, "POST", "/user/registering", input, "")
	if err != nil {
		t.Fatal(err)
	}
	// Read minted identifiers from the committed document. Body syntax, member
	// ordering, omission of the hint, and the cookie projection remain literals.
	var stored struct {
		UUID  string `bson:"UUID"`
		UID   int64  `bson:"uid"`
		Token string `bson:"token"`
		Hint  string `bson:"userDataBootstrapHint"`
	}
	if err := db.Collection("user-auths").FindOne(ctx, bson.M{"emailLowerCase": email}).Decode(&stored); err != nil {
		t.Fatal(err)
	}
	if stored.UID != 1 || stored.UUID == "" || stored.Token == "" || stored.Hint == "" || stored.Hint == "undefined" {
		t.Fatal("registration did not mint fresh persisted credentials")
	}
	want := fmt.Sprintf("{\"success\":true,\"message\":\"用户注册成功\",\"UUID\":%q,\"uid\":1,\"token\":%q}\n", stored.UUID, stored.Token)
	if status != 200 || string(entity) != want || !slices.Equal(h.Values("Cache-Control"), []string{"no-store"}) || !slices.Equal(h.Values("Content-Type"), []string{"application/json; charset=utf-8"}) {
		t.Fatal("registration status, headers, or entity diverged from persisted credentials")
	}
	set := h.Values("Set-Cookie")
	if len(set) != 5 {
		t.Fatal("registration must write five cookies")
	}
	first, err := http.ParseSetCookie(set[0])
	if err != nil {
		t.Fatal(err)
	}
	date, err := http.ParseTime(h.Get("Date"))
	if err != nil {
		t.Fatal(err)
	}
	if delta := first.Expires.Sub(date) - 365*24*time.Hour; delta < -3*time.Second || delta > 3*time.Second {
		t.Fatal("registration expiry changed")
	}
	policy := "; Path=/; Expires=" + first.Expires.UTC().Format(http.TimeFormat) + "; Max-Age=31536000; HttpOnly; Secure; SameSite="
	wants := []string{"token=" + stored.Token + policy + "Strict", "email=" + email + policy + "Strict", "uid=1" + policy + "Lax", "uuid=" + stored.UUID + policy + "Strict", "user-data-bootstrap-hint=undefined" + policy + "Lax"}
	if !slices.Equal(set, wants) {
		t.Fatal("registration Set-Cookie order, values, or attributes changed")
	}
	for _, name := range []string{"user-infos", "user-settings"} {
		n, err := db.Collection(name).CountDocuments(ctx, bson.M{"UUID": stored.UUID, "uid": stored.UID})
		if err != nil || n != 1 {
			t.Fatalf("registration %s committed count %d (%v)", name, n, err)
		}
	}
	n, err := db.Collection("user-invitation-codes").CountDocuments(ctx, bson.M{"invitationCode": invite, "assignee": stored.UID})
	if err != nil || n != 1 {
		t.Fatalf("registration invitation claim count %d (%v)", n, err)
	}
}

func (tc identityWire) request(t *testing.T, site *fixtures.Server) http.Header {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), tc.method, site.URL+tc.path, strings.NewReader(tc.payload))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", tc.cookies)
	req.Header.Set("Origin", "https://wire.example")
	if tc.payload != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := site.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != tc.status || string(raw) != tc.body {
		t.Fatalf("%s %s: got %d %q, want %d %q", tc.method, tc.path, res.StatusCode, raw, tc.status, tc.body)
	}
	for key, value := range map[string]string{"Content-Type": tc.contentType, "Cache-Control": tc.cacheControl} {
		var want []string
		if value != "" {
			want = []string{value}
		}
		if got := res.Header.Values(key); !slices.Equal(got, want) {
			t.Fatalf("%s %s: %s %q, want %q", tc.method, tc.path, key, got, want)
		}
	}
	return res.Header
}

func identityJSON(method, path, input, cookie, entity string) identityWire {
	return identityWire{method, path, input, cookie, 200, "application/json; charset=utf-8", "no-store", entity + "\n"}
}

// Fetch first so minted identifiers and timestamps can be read independently
// from Mongo after the response has completed.
func adminEntity(t *testing.T, site *fixtures.Server, method, path, payload, cookie, cache string) string {
	t.Helper()
	status, h, raw, err := testsupport.RequestWithHeaders(t.Context(), site.Client(), site.URL, method, path, payload, cookie)
	if err != nil {
		t.Fatal(err)
	}
	var wantCache []string
	if cache != "" {
		wantCache = []string{cache}
	}
	if status != 200 || !slices.Equal(h.Values("Content-Type"), []string{"application/json; charset=utf-8"}) || !slices.Equal(h.Values("Cache-Control"), wantCache) || len(h.Values("Set-Cookie")) != 0 {
		t.Fatalf("%s %s: status %d, Content-Type %q, Cache-Control %q, Set-Cookie count %d, body %q", method, path, status, h.Values("Content-Type"), h.Values("Cache-Control"), len(h.Values("Set-Cookie")), raw)
	}
	return string(raw)
}

func checkAdminEntity(t *testing.T, got, want string) {
	t.Helper()
	if got != want+"\n" {
		t.Fatalf("got %q, want %q", got, want+"\n")
	}
}

func TestRBACWireGrantsAndRevocation(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	adminPaths := bson.A{"/rbac/createRbacApiPath", "/rbac/getRbacApiPath", "/rbac/deleteRbacApiPath", "/rbac/createRbacRole", "/rbac/deleteRbacRole", "/rbac/getRbacRole", "/rbac/updateApiPathPermissionsForRole", "/rbac/adminUpdateUserRole", "/rbac/adminGetUserRolesByUid"}
	for _, fixture := range []struct {
		name string
		row  bson.M
	}{
		{"rbac-roles", bson.M{"roleName": "operators", "apiPathPermissions": adminPaths}},
		{"user-auths", bson.M{"_id": "admin-id", "UUID": "actor", "uid": int64(1), "token": "a-token", "email": "actor@example.test", "emailLowerCase": "actor@example.test", "roles": bson.A{"operators"}}},
		{"user-auths", bson.M{"_id": "member-id", "UUID": "member", "uid": int64(2), "token": "m-token", "email": "member@example.test", "emailLowerCase": "member@example.test", "roles": bson.A{}}},
		{"user-infos", bson.M{"UUID": "member", "uid": int64(2), "username": "Member"}},
	} {
		if _, err := db.Collection(fixture.name).InsertOne(ctx, fixture.row); err != nil {
			t.Fatal(err)
		}
	}
	site := fixtures.Start(t, "dev", db)
	const admin = "uuid=actor; token=a-token; uid=1"
	const member = "uuid=member; token=m-token; uid=2"
	const grant = "/user/adminGetUserInfo"
	const pathInput = `{"apiPath":"/user/adminGetUserInfo","apiPathColor":"#66CCFFFF"}`
	const roleInput = `{"roleName":"reviewer"}`
	rbac := func(method, path, input string) string {
		t.Helper()
		return adminEntity(t, site, method, "/rbac/"+path, input, admin, "")
	}
	count := func(collection string, filter bson.M, want int64) {
		t.Helper()
		n, err := db.Collection(collection).CountDocuments(ctx, filter)
		if err != nil || n != want {
			t.Fatalf("%s filter %v got count %d, want %d (%v)", collection, filter, n, want, err)
		}
	}
	// _id and __v occur in the path listing, but not in the creation response.
	created := rbac("POST", "createRbacApiPath", pathInput)
	var path struct {
		ID      bson.ObjectID `bson:"_id"`
		UUID    string        `bson:"apiPathUuid"`
		Created int64         `bson:"createDateTime"`
		Edited  int64         `bson:"editDateTime"`
	}
	if err := db.Collection("rbac-api-lists").FindOne(ctx, bson.M{"apiPath": grant, "__v": 0}).Decode(&path); err != nil || path.ID.IsZero() || path.UUID == "" || path.Created <= 0 || path.Edited != path.Created {
		t.Fatalf("invalid stored path identity or times: %+v (%v)", path, err)
	}
	pathFields := fmt.Sprintf(`"apiPathUuid":%q,"apiPath":"/user/adminGetUserInfo","apiPathColor":"#66CCFFFF","creatorUuid":"actor","lastEditorUuid":"actor","createDateTime":%d,"editDateTime":%d`, path.UUID, path.Created, path.Edited)
	pathListFields := fmt.Sprintf(`"_id":%q,"__v":0,%s`, path.ID.Hex(), pathFields)
	checkAdminEntity(t, created, `{"success":true,"message":"创建 RBAC API 路径成功","result":{`+pathFields+`,"isAssignedOnce":false}}`)
	listPath := func(assigned string) {
		t.Helper()
		checkAdminEntity(t, rbac("GET", "getRbacApiPath?page=1&apiPath=adminGetUserInfo", ""), `{"success":true,"message":"查询 RBAC API 路径成功","result":[{`+pathListFields+`,"isAssignedOnce":`+assigned+`}],"count":1}`)
	}
	listPath("false")
	created = rbac("POST", "createRbacRole", roleInput)
	var role struct {
		ID      bson.ObjectID `bson:"_id"`
		UUID    string        `bson:"roleUuid"`
		Created int64         `bson:"createDateTime"`
		Edited  int64         `bson:"editDateTime"`
	}
	readRole := func() {
		t.Helper()
		if err := db.Collection("rbac-roles").FindOne(ctx, bson.M{"roleName": "reviewer", "__v": 0}).Decode(&role); err != nil || role.ID.IsZero() || role.UUID == "" || role.Created <= 0 || role.Edited < role.Created {
			t.Fatalf("invalid stored role identity or times: %+v (%v)", role, err)
		}
	}
	roleFields := func(permissions string) string {
		return fmt.Sprintf(`"_id":%q,"__v":0,"roleUuid":%q,"roleName":"reviewer","apiPathPermissions":%s,"creatorUuid":"actor","lastEditorUuid":"actor","createDateTime":%d,"editDateTime":%d`, role.ID.Hex(), role.UUID, permissions, role.Created, role.Edited)
	}
	readRole()
	checkAdminEntity(t, created, `{"success":true,"message":"创建 RBAC 角色成功","result":{`+roleFields("[]")+`}}`)
	const permissions = `["/user/adminGetUserInfo"]`
	setPermissions := func(values string) {
		t.Helper()
		got := rbac("POST", "updateApiPathPermissionsForRole", `{"roleName":"reviewer","apiPathPermissions":`+values+`}`)
		readRole()
		checkAdminEntity(t, got, `{"success":true,"message":"为角色更新 API 路径权限成功","result":{`+roleFields(values)+`}}`)
	}
	setPermissions(permissions)
	listPath("true")
	checkAdminEntity(t, rbac("GET", "getRbacRole?page=1&roleName=reviewer", ""), `{"success":true,"message":"查询 RBAC API 路径成功","result":[{`+roleFields(permissions)+`,"apiPathList":[{`+pathListFields+`}]}],"count":1}`)
	checkAdminEntity(t, rbac("GET", "getRbacRole?page=2&pageSize=1&roleName=reviewer", ""), `{"success":true,"message":"查询 RBAC API 路径成功","result":[],"count":1}`)
	setRoles := func(values string, names bson.A) {
		t.Helper()
		checkAdminEntity(t, rbac("POST", "adminUpdateUserRole", `{"uid":2,"newRoles":`+values+`}`), `{"success":true,"message":"管理员更新用户角色成功"}`)
		count("user-auths", bson.M{"uid": 2, "roles": names, "editDateTime": bson.M{"$gt": 0}}, 1)
	}
	setRoles(`["reviewer"]`, bson.A{"reviewer"})
	checkAdminEntity(t, rbac("GET", "adminGetUserRolesByUid?uid=2", ""), `{"success":true,"message":"通过 UID 获取一个用户的角色成功","result":{"_id":"member-id","uid":2,"uuid":"member","username":"Member","roles":[{`+roleFields(permissions)+`}]}}`)
	// A granted member reaches the business validator with an invalid page.
	// Reusing the same HTTP session after revoke must stop at the path gate.
	allowed := func() {
		t.Helper()
		checkAdminEntity(t, adminEntity(t, site, "GET", grant+"?page=0", "", member, "no-store"), `{"success":false,"message":"管理员获取用户信息失败，请求参数不合法","totalCount":0}`)
	}
	denied := func() {
		t.Helper()
		tc := identityWire{"GET", grant + "?page=0", "", member, 403, "text/plain; charset=utf-8", "", "用户 UUID: member 在访问 /user/adminGetUserInfo 的权限不足，或者用户不存在"}
		h := tc.request(t, site)
		if len(h.Values("Set-Cookie"))+len(h.Values("Access-Control-Allow-Origin")) != 0 {
			t.Fatal("revoked path returned session or CORS headers")
		}
	}
	allowed()
	checkAdminEntity(t, rbac("DELETE", "deleteRbacApiPath", pathInput), `{"success":false,"message":"删除 RBAC API 路径失败，该 API 路径已经被绑定到一个角色，请先将其从角色中移出才能删除。","isAssigned":true}`)
	count("rbac-api-lists", bson.M{"_id": path.ID}, 1)
	setRoles("[]", bson.A{})
	denied()
	checkAdminEntity(t, rbac("GET", "adminGetUserRolesByUid?uid=2", ""), `{"success":true,"message":"通过 UID 获取一个用户的角色成功","result":{"_id":"member-id","uid":2,"uuid":"member","username":"Member","roles":[]}}`)
	setRoles(`["reviewer"]`, bson.A{"reviewer"})
	allowed()
	setPermissions("[]")
	count("rbac-roles", bson.M{"_id": role.ID, "apiPathPermissions": bson.A{}}, 1)
	denied()
	listPath("false")
	checkAdminEntity(t, rbac("GET", "getRbacRole?page=1&roleName=reviewer", ""), `{"success":true,"message":"查询 RBAC API 路径成功","result":[{`+roleFields("[]")+`,"apiPathList":[]}],"count":1}`)
	checkAdminEntity(t, rbac("DELETE", "deleteRbacApiPath", pathInput), `{"success":true,"message":"删除 RBAC API 路径成功","isAssigned":false}`)
	checkAdminEntity(t, rbac("DELETE", "deleteRbacRole", roleInput), `{"success":true,"message":"删除 RBAC 角色成功"}`)
	count("rbac-api-lists", bson.M{"_id": path.ID}, 0)
	count("rbac-roles", bson.M{"_id": role.ID}, 0)
}

func TestProfileWireReviewAndPersistence(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	for _, f := range []struct {
		name string
		row  bson.M
	}{
		{"rbac-roles", bson.M{"roleName": "staff", "apiPathPermissions": bson.A{"/user/adminGetUserInfo", "/user/adminEditUserInfo", "/user/approveUserInfo", "/user/adminClearUserInfo", "/user/blocked/info"}}},
		{"user-auths", bson.M{"_id": "operator-row", "UUID": "a", "uid": int64(1), "token": "token-a", "roles": bson.A{"staff", "blocked"}, "email": "a@example.test", "emailLowerCase": "a@example.test"}},
		{"user-auths", bson.M{"_id": "target-row", "UUID": "b", "uid": int64(2), "token": "token-b", "roles": bson.A{}, "email": "b@example.test", "emailLowerCase": "b@example.test"}},
		{"user-infos", bson.M{"UUID": "a", "uid": int64(1), "username": "Alice", "isUpdatedAfterReview": false}},
		{"user-infos", bson.M{"UUID": "b", "uid": int64(2), "username": "Before", "isUpdatedAfterReview": true}},
		{"user-invitation-codes", bson.M{"assigneeUUID": "b", "invitationCode": "invite-fixture"}},
	} {
		if _, err := db.Collection(f.name).InsertOne(ctx, f.row); err != nil {
			t.Fatal(err)
		}
	}
	site := fixtures.Start(t, "dev", db)
	const cookie = "uuid=a; token=token-a; uid=1"
	const adminList = "adminGetUserInfo?uid=2&page="
	const request = `{"uid":2,"userInfo":{"isUpdatedAfterReview":false}}`
	review := func(method, path, payload string) string {
		t.Helper()
		return adminEntity(t, site, method, "/user/"+path, payload, cookie, "no-store")
	}
	checkList := func(path, rows string, count int) {
		t.Helper()
		want := fmt.Sprintf(`{"success":true,"message":"管理员获取用户信息成功","result":%s,"totalCount":%d}`, rows, count)
		checkAdminEntity(t, review("GET", path, ""), want)
	}
	// UID filtering applies after the page window. The count and data query
	// therefore legitimately disagree on an empty first page.
	checkList(adminList+"1&pageSize=1", "[]", 1)
	const before = `[{"UUID":"b","_id":"target-row","email":"b@example.test","invitationCode":"invite-fixture","isUpdatedAfterReview":true,"roles":[],"uid":2,"username":"Before"}]`
	const pending = adminList + "2&pageSize=1&isOnlyShowUserInfoUpdatedAfterReview=true"
	checkList(pending, before, 1)
	checkAdminEntity(t, review("GET", "blocked/info?uid=2", ""), `{"success":true,"message":"获取所有被封禁用户的信息成功","result":[{"UUID":"a","_id":"operator-row","email":"a@example.test","roles":["staff","blocked"],"uid":1,"username":"Alice"}],"totalCount":1}`)
	checkAdminEntity(t, review("POST", "adminEditUserInfo", request), `{"success":false,"message":"管理员编辑用户信息时出错，未知错误"}`)
	countProfile := func(fields bson.M) {
		t.Helper()
		fields["UUID"] = "b"
		n, err := db.Collection("user-infos").CountDocuments(ctx, fields)
		if err != nil || n != 1 {
			t.Fatalf("profile count %d for %v (%v)", n, fields, err)
		}
	}
	countProfile(bson.M{"username": "Before", "isUpdatedAfterReview": true, "editDateTime": bson.M{"$exists": false}})
	checkList(pending, before, 1)
	checkAdminEntity(t, review("POST", "approveUserInfo", `{"UUID":"b"}`), `{"success":true,"message":"管理员通过用户信息审核成功"}`)
	var profile struct {
		Name   string `bson:"username"`
		Edited int64  `bson:"editDateTime"`
	}
	readProfile := func() {
		t.Helper()
		if err := db.Collection("user-infos").FindOne(ctx, bson.M{"UUID": "b", "isUpdatedAfterReview": false}).Decode(&profile); err != nil || profile.Edited <= 0 {
			t.Fatalf("invalid persisted review: %+v (%v)", profile, err)
		}
	}
	readProfile()
	checkList(pending, "[]", 0)
	const regular = adminList + "2&pageSize=1"
	checkList(regular, fmt.Sprintf(`[{"UUID":"b","_id":"target-row","editDateTime":%d,"email":"b@example.test","invitationCode":"invite-fixture","isUpdatedAfterReview":false,"roles":[],"uid":2,"username":"Before"}]`, profile.Edited), 1)
	checkAdminEntity(t, review("POST", "adminEditUserInfo", `{"uid":2,"userInfo":{"username":"NewName","signature":"changed","userProfileMarkdown":"ignored"}}`), `{"success":true,"message":"管理员编辑用户信息成功"}`)
	countProfile(bson.M{"username": "NewName", "signature": "changed", "editOperatorUUID": "a", "userProfileMarkdown": bson.M{"$exists": false}})
	readProfile()
	checkList(regular, fmt.Sprintf(`[{"UUID":"b","_id":"target-row","editDateTime":%d,"editOperatorUUID":"a","email":"b@example.test","invitationCode":"invite-fixture","isUpdatedAfterReview":false,"roles":[],"signature":"changed","uid":2,"username":"NewName"}]`, profile.Edited), 1)
	checkAdminEntity(t, review("POST", "adminClearUserInfo", `{"uid":2}`), `{"success":true,"message":"管理员清空某个用户的信息成功"}`)
	countProfile(bson.M{"userProfileMarkdown": "", "label": bson.A{}, "userLinkedAccounts": bson.A{}, "userWebsite.websiteName": "", "userWebsite.websiteUrl": ""})
	readProfile()
	if !strings.HasPrefix(profile.Name, "b_") || len(profile.Name) != 8 {
		t.Fatalf("unexpected generated pseudonym %q", profile.Name)
	}
	checkList(regular, fmt.Sprintf(`[{"UUID":"b","_id":"target-row","avatar":"","editDateTime":%d,"editOperatorUUID":"a","email":"b@example.test","gender":"","invitationCode":"invite-fixture","isUpdatedAfterReview":false,"roles":[],"signature":"","uid":2,"userBannerImage":"","userBirthday":"","userNickname":"[cleaned]","username":%q}]`, profile.Edited, profile.Name), 1)
}

func TestIdentityWireEntitiesAndCookies(t *testing.T) {
	ctx, db := mongotest.MongoDatabase(t, time.Minute)
	site := fixtures.StartWithConfig(t, "dev", db, map[string]string{"CORS_ALLOWED_ORIGINS": "https://wire.example", "ADMISSION_ALLOWED_ORIGINS": "https://wire.example"})
	const email = "Member@example.test"
	const cookie = "uid=17; uuid=identity-wire-member; token=fixture-token"
	hash, err := bcrypt.GenerateFromPassword([]byte("fixture-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	accounts := db.Collection("user-auths")
	created := time.Now().UnixMilli()
	account := bson.M{"_id": "wire-primary", "UUID": "identity-wire-member", "uid": int64(17), "token": "fixture-token", "email": email, "emailLowerCase": "member@example.test", "passwordHashHash": string(hash), "passwordHint": "old hint", "userDataBootstrapHint": "fixture-hint", "authenticatorType": "none", "roles": bson.A{"wire-role"}, "userCreateDateTime": created}
	if _, err := accounts.InsertOne(ctx, account); err != nil {
		t.Fatal(err)
	}
	const paths = "/rbac/getRbacApiPath"
	const secret = "/secret/getStgEnvBackEndSecret"
	if _, err := db.Collection("rbac-roles").InsertOne(ctx, bson.M{"roleName": "wire-role", "apiPathPermissions": bson.A{paths, secret, "/user/adminEditUserInfo", "/user/getUserByInvitationCode"}}); err != nil {
		t.Fatal(err)
	}
	check := func(tc identityWire) {
		t.Helper()
		h := tc.request(t, site)
		if values := h.Values("Set-Cookie"); len(values) != 0 {
			t.Fatalf("unexpected cookie on %s", tc.path)
		}
	}

	for _, tc := range []identityWire{
		identityJSON("POST", "/user/registering", "{}", "", `{"success":false,"message":"用户注册失败：提交的用户信息不合法"}`),
		identityJSON("POST", "/user/update/email", "{}", cookie, `{"success":false,"message":"用户邮箱更新失败，请求参数不合法"}`),
		identityJSON("POST", "/user/update/password", "{}", cookie, `{"success":false,"message":"修改密码失败，参数不合法！"}`),
		identityJSON("POST", "/user/forgot/password", "{}", "", `{"success":false,"message":"找回密码失败，参数不合法！"}`),
		identityJSON("POST", "/user/login", "{}", "", `{"success":false,"message":"用户登录失败：提交的用户信息不合法"}`),
		identityJSON("POST", "/user/login", `{"email":"missing@example.test","passwordHash":"x"}`, "", `{"success":false,"message":"用户登录失败：用户未注册或信息异常","email":"missing@example.test"}`),
		identityJSON("POST", "/user/login", `{"email":"Member@example.test","passwordHash":"x"}`, "", `{"success":false,"message":"登录失败","email":"Member@example.test","passwordHint":"old hint"}`),
		identityJSON("GET", "/user/check", "", "", `{"success":false,"message":"用户校验失败！","userTokenOk":false}`),
		identityJSON("GET", "/user/check", "", cookie, `{"success":true,"message":"用户校验成功","userTokenOk":true}`),
		identityJSON("GET", "/user/existsCheck?email=member%40example.test", "", "", `{"success":true,"message":"用户邮箱已存在","exists":true}`),
		identityJSON("POST", "/user/checkInvitationCode", `{"invitationCode":"bad"}`, "", `{"success":false,"message":"检查邀请码可用性失败，参数不合法","isAvailableInvitationCode":false}`),
		identityJSON("POST", "/user/checkInvitationCode", `{"invitationCode":"KIRA-A123-B123"}`, "", `{"success":true,"message":"邀请码检查未通过","isAvailableInvitationCode":false}`),
		identityJSON("GET", "/user/myInvitationCode", "", "", `{"success":false,"message":"获取自己的邀请码失败，非法用户！","invitationCodeResult":[]}`),
		identityJSON("GET", "/user/myInvitationCode", "", cookie, `{"success":true,"message":"已成功获取邀请码列表","invitationCodeResult":[]}`),
		identityJSON("POST", "/user/createInvitationCode", "{}", cookie, `{"success":true,"message":"生成邀请码失败，未超出邀请码生成期限，正在冷却中（用户第一次创建邀请码）","isCoolingDown":true}`),
		identityJSON("GET", "/user/checkUsername?username=--", "", "", `{"success":false,"message":"用户名不合法","isAvailableUsername":true}`),
		identityJSON("GET", "/user/getUserByInvitationCode?invitationCode=KIRA-A123-B123", "", cookie, `{"success":false,"message":"管理员以邀请码查询用户失败，未找到用户信息","userInfoResult":{}}`),
		identityJSON("POST", "/user/adminEditUserInfo", `{"uid":17,"userInfo":{"isUpdatedAfterReview":false}}`, cookie, `{"success":false,"message":"管理员编辑用户信息时出错，未知错误"}`),
		identityJSON("GET", "/user/info?uid=1234", "", "", `{"success":false,"message":"获取用户信息时失败，结果异常","isBlocked":false,"isBlockedByOther":false,"isHidden":false}`),
		identityJSON("POST", "/user/settings", "{}", "", `{"success":false,"message":"获取用户个性设置失败，用户验证时未通过"}`),
		identityJSON("POST", "/user/settings/update", "{}", "", `{"success":false,"message":"更新或创建用户设置失败，非法用户！"}`),
		{"GET", "/user/avatar/preUpload", "", "", 200, "application/json; charset=utf-8", "", "{\"success\":false,\"message\":\"上传失败，无法获取上传权限\"}\n"},
		identityJSON("GET", "/user/exists?uid=0", "", "", `{"success":false,"message":"获取用户是否存在时失败，请求参数不合法","exists":false}`),
		identityJSON("POST", "/user/getUserBootstrapDataByHintController", "{}", "", `{"success":false,"message":"根据 uid 和标识获取用户初始化数据失败，uid 或 userDataBootstrapHint 为空"}`),
		identityJSON("GET", "/user/checkUserHave2FAByEmail", "", "", `{"success":false,"message":"通过 Email 检查用户是否已开启 2FA 身份验证器失败，邮箱为空","have2FA":false}`),
		identityJSON("GET", "/user/checkUserHave2FAByEmail?email=missing%40example.test", "", "", `{"success":false,"message":"通过 Email 检查用户是否已开启 2FA 身份验证器失败，未找到用户数据","have2FA":false}`),
		identityJSON("GET", "/user/checkUserHave2FAByUUID", "", "", `{"success":false,"message":"通过 UUID 检查用户是否已开启 2FA 身份验证器失败，非法用户","have2FA":false}`),
		identityJSON("GET", "/user/checkUserHave2FAByUUID", "", cookie, `{"success":true,"message":"用户未开启 2FA","have2FA":false}`),
		identityJSON("POST", "/user/createTotpAuthenticator", "{}", "", `{"success":false,"message":"创建 TOTP 身份验证器失败，非法用户","isExists":false}`),
		identityJSON("POST", "/user/createEmailAuthenticator", "{}", "", `{"success":false,"message":"创建 Email 身份验证器失败，非法用户","isExists":false}`),
		identityJSON("POST", "/user/confirmUserTotpAuthenticator", "{}", "", `{"success":false,"message":"确认绑定 TOTP 设备失败，非法用户"}`),
		identityJSON("DELETE", "/user/deleteTotpAuthenticatorByTotpVerificationCodeController", "{}", "", `{"success":false,"message":"已登录用户通过密码和 TOTP 验证码删除身份验证器失败，参数不合法"}`),
		identityJSON("DELETE", "/user/deleteUserEmailAuthenticator", "{}", "", `{"success":false,"message":"用户删除 Email 2FA失败，参数不合法"}`),
		identityJSON("POST", "/user/sendGeneralEmailVerificationCode", "{}", "", `{"success":false,"message":"发送通用邮箱验证码失败，参数不合法","isCoolingDown":false,"isMaxDailyCreateAttempts":false,"isMaxDailyVerifierAttempts":false}`),
		identityJSON("POST", "/user/sendGeneral2FAEmailVerificationCode", "{}", "", `{"success":false,"message":"发送通用 2FA 邮箱验证码失败，参数不合法","isUsingOtherVerificationMethodOtherThanEmail":false,"isCoolingDown":false,"isMaxDailyCreateAttempts":false,"isMaxDailyVerifierAttempts":false}`),
		{"GET", paths, "", "", 500, "text/plain; charset=utf-8", "", "用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID"},
		{"GET", paths, "", "uuid=absent", 403, "text/plain; charset=utf-8", "", "用户 UUID: absent 在访问 /rbac/getRbacApiPath 的权限不足，或者用户不存在"},
		{"GET", paths + "?page=1", "", cookie, 200, "application/json; charset=utf-8", "", "{\"success\":false,\"message\":\"获取 RBAC API 路径 失败，获取数据失败\"}\n"},
		identityJSON("GET", secret, "", cookie, `{"success":false,"message":"获取预生产环境后端环境变量机密失败，未连接 AWS Secret Manage","result":{}}`),
		{"GET", "/", "", "", 200, "text/plain; charset=utf-8", "", "Hello World"},
		{"GET", "/02/koa/hello?something=Beautiful&something=Beautiful", "", "", 200, "text/plain; charset=utf-8", "", "Hello World"},
		{"HEAD", "/?something=Beautiful", "", "", 200, "text/plain; charset=utf-8", "", ""},
		{"HEAD", "/02/koa/hello?something=Beautiful", "", "", 200, "text/plain; charset=utf-8", "", ""},
		{"GET", "/healthz", "", "", 200, "application/json", "", "{\"status\":\"ok\"}"},
		{"GET", "/readyz", "", "", 200, "application/json", "no-store", "{\"status\":\"ready\"}"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			h := tc.request(t, site)
			if len(h.Values("Set-Cookie")) != 0 {
				t.Fatal("unexpected cookie")
			}
			origins := []string{"https://wire.example"}
			credentials := []string{"true"}
			if tc.contentType == "text/plain; charset=utf-8" && tc.status >= 400 {
				origins, credentials = nil, nil
			}
			if !slices.Equal(h.Values("Access-Control-Allow-Origin"), origins) || !slices.Equal(h.Values("Access-Control-Allow-Credentials"), credentials) {
				t.Fatalf("unexpected CORS headers %q, %q", h.Values("Access-Control-Allow-Origin"), h.Values("Access-Control-Allow-Credentials"))
			}
		})
	}
	// Unauthenticated protected operations must stop before their individual
	// payload validators. These path/method pairs are independent of the catalog.
	for _, key := range []string{
		"POST /user/update/info", "GET /user/blocked/info", "GET /user/adminGetUserInfo",
		"POST /user/approveUserInfo", "POST /user/adminClearUserInfo", "POST /user/adminRotationAllUserDataBootstrapHintController",
		"POST /rbac/createRbacApiPath", "DELETE /rbac/deleteRbacApiPath", "POST /rbac/createRbacRole", "DELETE /rbac/deleteRbacRole",
		"GET /rbac/getRbacRole", "POST /rbac/updateApiPathPermissionsForRole", "POST /rbac/adminUpdateUserRole", "GET /rbac/adminGetUserRolesByUid",
	} {
		t.Run(key+" without session", func(t *testing.T) {
			method, path, _ := strings.Cut(key, " ")
			tc := identityWire{method, path, "", "", 500, "text/plain; charset=utf-8", "", "用户执行 RBAC 鉴权时失败，未提供 UUID 或 UID"}
			h := tc.request(t, site)
			for _, key := range []string{"Set-Cookie", "Access-Control-Allow-Origin", "Access-Control-Allow-Credentials"} {
				if values := h.Values(key); len(values) != 0 {
					t.Fatalf("rejection wrote %s %q", key, values)
				}
			}
		})
	}

	login := identityJSON("POST", "/user/login", `{"email":"Member@example.test","passwordHash":"fixture-password"}`, "", `{"success":true,"message":"用户登录成功","UUID":"identity-wire-member","uid":17,"token":"fixture-token","email":"Member@example.test","userDataBootstrapHint":"fixture-hint","authenticatorType":"none"}`)
	h := login.request(t, site)
	// Date and Expires come from separate clock reads. The five Set-Cookie values
	// must share the same expiry. Validate its RFC wire form and advertised TTL.
	set := h.Values("Set-Cookie")
	if len(set) != 5 {
		t.Fatalf("login set %d cookies", len(set))
	}
	c, err := http.ParseSetCookie(set[0])
	if err != nil {
		t.Fatal(err)
	}
	date, err := http.ParseTime(h.Get("Date"))
	if err != nil {
		t.Fatal(err)
	}
	const year = 365 * 24 * time.Hour
	if age := c.Expires.Sub(date); age < year-3*time.Second || age > year+3*time.Second {
		t.Fatalf("invalid login expiry %s", age)
	}
	wantSet := []string{"token=fixture-token", "email=Member@example.test", "uid=17", "uuid=identity-wire-member", "user-data-bootstrap-hint=fixture-hint"}
	for i := range wantSet {
		mode := "Strict"
		if i == 2 || i == 4 {
			mode = "Lax"
		}
		wantSet[i] += "; Path=/; Expires=" + c.Expires.UTC().Format(http.TimeFormat) + "; Max-Age=31536000; HttpOnly; Secure; SameSite=" + mode
	}
	if !slices.Equal(set, wantSet) {
		t.Fatalf("login Set-Cookie array %q", set)
	}
	// Cookie credentials override conflicting body values field by field. This
	// fixture supplies the persisted timestamp independently of the HTTP reply.
	self := identityJSON("POST", "/user/self", `{"uuid":"different","token":"different"}`, cookie,
		`{"success":true,"message":"获取用户信息成功","result":{"_id":"wire-primary","authenticatorType":"none","email":"Member@example.test","roles":["wire-role"],"uid":17,"userCreateDateTime":`+strconv.FormatInt(created, 10)+`,"userDataBootstrapHint":"fixture-hint","uuid":"identity-wire-member"}}`)
	refreshed := self.request(t, site)
	values := refreshed.Values("Set-Cookie")
	if len(values) != 2 {
		t.Fatalf("self refresh contains %d cookies", len(values))
	}
	refCookie, err := http.ParseSetCookie(values[0])
	if err != nil {
		t.Fatal(err)
	}
	refDate, err := http.ParseTime(refreshed.Get("Date"))
	if err != nil {
		t.Fatal(err)
	}
	if age := refCookie.Expires.Sub(refDate); age < year-3*time.Second || age > year+3*time.Second {
		t.Fatalf("invalid self expiry %s", age)
	}
	suffix := "; Path=/; Expires=" + refCookie.Expires.UTC().Format(http.TimeFormat) + "; Max-Age=31536000; HttpOnly; Secure; SameSite=Lax"
	if !slices.Equal(values, []string{"uid=17" + suffix, "user-data-bootstrap-hint=fixture-hint" + suffix}) {
		t.Fatal("self refresh cookie projection changed")
	}
	selector := bson.M{"UUID": "identity-wire-member"}
	setFactor := func(kind string) {
		t.Helper()
		if _, err := accounts.UpdateOne(ctx, selector, bson.M{"$set": bson.M{"authenticatorType": kind}}); err != nil {
			t.Fatal(err)
		}
	}
	setFactor("email")
	check(identityJSON("GET", "/user/checkUserHave2FAByUUID", "", cookie, `{"success":true,"message":"用户已开启 Email 2FA","have2FA":true,"type":"email"}`))
	check(identityJSON("POST", "/user/createEmailAuthenticator", "{}", cookie, `{"success":false,"message":"创建 Email 身份验证器失败，已开启 EMAIL 2FA","isExists":true,"existsAuthenticatorType":"email"}`))
	setFactor("totp")
	check(identityJSON("GET", "/user/checkUserHave2FAByUUID", "", cookie, `{"success":false,"message":"获取 TOTP 身份验证器失败","have2FA":false}`))
	if _, err := db.Collection("user-totp-authenticators").InsertOne(ctx, bson.M{"UUID": "identity-wire-member", "enabled": true, "createDateTime": int64(123456789)}); err != nil {
		t.Fatal(err)
	}
	check(identityJSON("GET", "/user/checkUserHave2FAByUUID", "", cookie, `{"success":true,"message":"用户已开启 TOTP 2FA","have2FA":true,"type":"totp","totpCreationDateTime":123456789}`))

	clear := []string{
		"token=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; Max-Age=0; HttpOnly; Secure; SameSite=Strict",
		"email=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; Max-Age=0; HttpOnly; Secure; SameSite=Strict",
		"uid=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; Max-Age=0; HttpOnly; Secure; SameSite=Lax",
		"uid=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; Max-Age=0; HttpOnly; Secure; SameSite=Strict",
		"uuid=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; Max-Age=0; HttpOnly; Secure; SameSite=Strict",
		"user-data-bootstrap-hint=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; Max-Age=0; HttpOnly; Secure; SameSite=Lax",
	}
	for _, tc := range []identityWire{
		identityJSON("POST", "/user/self", "{}", "", `{"success":false,"message":"通过 UUID 获取用户信息失败，uuid 或 token 为空"}`),
		identityJSON("GET", "/user/logout", "", cookie, `{"success":true,"message":"登出成功"}`),
	} {
		if got := tc.request(t, site).Values("Set-Cookie"); !slices.Equal(got, clear) {
			t.Fatalf("%s clear Set-Cookie array %q", tc.path, got)
		}
	}
	check(identityJSON("GET", "/user/check", "", cookie, `{"success":false,"message":"用户校验失败！非法用户！","userTokenOk":false}`))
}
