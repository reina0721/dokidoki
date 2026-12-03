package http

import (
	"context"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/mutation"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/community/blocking/internal/rules"
)

type CookieValues = struct{ UID, UUID, Token, Email, BootstrapHint string }
type Cookies interface {
	Read(*http.Request) CookieValues
	DecimalPrefix(string) (int64, bool)
}
type JSON interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Write(http.ResponseWriter, any)
}

func addRoute(out transport.Routes, method, path string, h http.HandlerFunc) error {
	id := method + " " + path
	return out.AddRoute(transport.Route{ID: id, Method: method, Path: path, OperationOwner: "block", OperationName: id, Handle: h})
}
func blockID(value any) *float64 {
	if value == nil {
		return nil
	}
	n, _ := value.(float64)
	return &n
}

type Mutations interface {
	Write(context.Context, string, string, rules.BlockKind, bool, BlockWriteInput) mutation.Change
}

func RegisterMutations(out transport.Routes, actions Mutations, cookies Cookies, codec JSON) error {
	mutation := func(kind rules.BlockKind, remove bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if !codec.Read(w, r, &body) {
				return
			}
			var input BlockWriteInput
			switch kind {
			case rules.BlockUser:
				input.BlockUID = blockID(body["blockUid"])
			case rules.BlockHide:
				input.HideUID = blockID(body["hideUid"])
			case rules.BlockTag:
				input.TagID = blockID(body["tagId"])
			case rules.BlockKeyword:
				input.Keyword, _ = body["blockKeyword"].(string)
			case rules.BlockRegex:
				input.Regex, _ = body["blockRegex"].(string)
			}
			c := cookies.Read(r)
			codec.Write(w, RenderChange(r.Context(), actions.Write(r.Context(), c.UUID, c.Token, kind, remove, input)))
		}
	}
	for _, r := range []struct {
		method, path string
		kind         rules.BlockKind
		remove       bool
	}{
		{"POST", "/block/user", rules.BlockUser, false},
		{"POST", "/block/hideuser", rules.BlockHide, false},
		{"POST", "/block/tag", rules.BlockTag, false},
		{"POST", "/block/keyword", rules.BlockKeyword, false},
		{"POST", "/block/regex", rules.BlockRegex, false},
		{"DELETE", "/block/delete/user", rules.BlockUser, true},
		{"DELETE", "/block/delete/hideuser", rules.BlockHide, true},
		{"DELETE", "/block/delete/tag", rules.BlockTag, true},
		{"DELETE", "/block/delete/keyword", rules.BlockKeyword, true},
		{"DELETE", "/block/delete/regex", rules.BlockRegex, true},
	} {
		if err := addRoute(out, r.method, r.path, mutation(r.kind, r.remove)); err != nil {
			return err
		}
	}
	return nil
}
