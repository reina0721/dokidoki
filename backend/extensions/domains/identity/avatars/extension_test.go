package avatars

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type capture struct {
	route transport.Route
	err   error
}

func (c *capture) AddRoute(r transport.Route) error { c.route = r; return c.err }
func TestBindingPreservesAvatarOperationAndPropagatesConflicts(t *testing.T) {
	c := new(capture)
	if err := BindHTTP(HTTPInputs{Routes: c}); err != nil {
		t.Fatal(err)
	}
	r := c.route
	if r.ID != "GET /user/avatar/preUpload" || r.Method != "GET" || r.Path != "/user/avatar/preUpload" || r.OperationOwner != "avatar" || r.OperationName != r.ID || r.Handle == nil {
		t.Fatal(r)
	}
	c.err = errors.New("path already owned")
	if err := BindHTTP(HTTPInputs{Routes: c}); !errors.Is(err, c.err) {
		t.Fatal(err)
	}
}

type subjectSession struct {
	token string
	uid   int64
}

func (s *subjectSession) ValidSession(_ context.Context, a struct {
	UUID string
	UID  *int64
}, token string) (bool, error) {
	return a.UID != nil && *a.UID == s.uid && token == s.token, nil
}

type signedUploads struct{ calls int }

func (s *signedUploads) AvatarUpload(_ context.Context, uid int64) (string, string, error) {
	s.calls++
	return "https://uploads.example.test/one", "avatar-" + strconv.FormatInt(uid, 10), nil
}

type httpCookies struct{}

func (httpCookies) Read(r *http.Request) (v struct{ UID, UUID, Token, Email, BootstrapHint string }) {
	for _, c := range r.Cookies() {
		switch c.Name {
		case "uid":
			v.UID = c.Value
		case "token":
			v.Token = c.Value
		}
	}
	return
}
func (httpCookies) DecimalPrefix(v string) (int64, bool) {
	n, e := strconv.ParseInt(v, 10, 64)
	return n, e == nil
}

type jsonResponse struct{}

func (jsonResponse) Encode(w http.ResponseWriter, v any) { _ = json.NewEncoder(w).Encode(v) }
func TestAvatarConsumesSelectedIdentityAndImagePorts(t *testing.T) {
	s := &subjectSession{uid: 7, token: "valid"}
	images := new(signedUploads)
	out := new(capture)
	if err := BindHTTP(HTTPInputs{Routes: out, Subjects: s, Images: images, Cookies: httpCookies{}, JSON: jsonResponse{}}); err != nil {
		t.Fatal(err)
	}
	for i, token := range []string{"invalid", "valid", "valid"} {
		if i == 2 {
			s.token = "rotated"
		}
		req := httptest.NewRequest("GET", "/user/avatar/preUpload", nil)
		req.AddCookie(&http.Cookie{Name: "uid", Value: "7"})
		req.AddCookie(&http.Cookie{Name: "token", Value: token})
		w := httptest.NewRecorder()
		out.route.Handle.ServeHTTP(w, req)
		var reply struct {
			Success            bool
			UserAvatarFilename string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || reply.Success != (i == 1) || reply.Success && reply.UserAvatarFilename != "avatar-7" {
			t.Fatal(reply, err)
		}
	}
	if images.calls != 1 {
		t.Fatal("unexpected signed uploads", images.calls)
	}
}
