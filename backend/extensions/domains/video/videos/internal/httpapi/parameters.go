package httpapi

import (
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"math"
	"net/http"
	"strconv"
	"strings"
)

type VideoCookies interface {
	Read(*http.Request) struct{ UID, UUID, Token, Email, BootstrapHint string }
	DecimalPrefix(string) (int64, bool)
}
type VideoCodec interface {
	Read(http.ResponseWriter, *http.Request, any) bool
	Decode(http.ResponseWriter, *http.Request, any, bool) (bool, bool)
	Write(http.ResponseWriter, any)
	Encode(http.ResponseWriter, any)
}

func parsedID(c VideoCookies, raw string) int64 {
	n, ok := c.DecimalPrefix(raw)
	if !ok {
		return -1
	}
	return n
}
func tagIDs(input map[string]any) []float64 {
	list, _ := input["tagId"].([]any)
	ids := make([]float64, 0, len(list))
	for _, item := range list {
		if n, ok := item.(float64); ok {
			ids = append(ids, n)
			continue
		}
		raw, ok := item.(string)
		if !ok {
			return nil
		}
		n, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
		if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
			return nil
		}
		ids = append(ids, n)
	}
	return ids
}
func videoRoute(out transport.Routes, owner, method, path string, h http.HandlerFunc) error {
	id := method + " " + path
	return out.AddRoute(transport.Route{ID: id, Method: method, Path: path, OperationOwner: owner, OperationName: id, Handle: h})
}
