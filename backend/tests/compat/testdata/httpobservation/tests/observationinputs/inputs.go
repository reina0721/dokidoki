package observationinputs

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Store interface {
	EmailExists(context.Context, string) (bool, error)
}
type Sessions interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Identity interface {
	Sessions
	AllowedPath(context.Context, Subject, string) (bool, error)
}
type Secret interface {
	Configured() bool
	GetString(context.Context, string) (string, bool, error)
}
type JSON interface {
	Write(http.ResponseWriter, any)
	Encode(http.ResponseWriter, any)
}
type Sources struct {
	Store    Store
	Subjects Sessions
	Identity Identity
	Secrets  Secret
	Ready    func(context.Context) error
	UseJSON  func(JSON)
}
type Instance struct {
	Sources
	Logger   *slog.Logger
	Observer telemetry.Observer
	Extra    []transport.Route
	Handler  http.Handler
	Listener host.Unit
}
