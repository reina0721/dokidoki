package codec

import (
	"context"
	"net/http"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
)

type ListSettings struct{ Active, Waiting int }

func LoadLists(ctx context.Context, s config.Section) (ListSettings, error) {
	out := ListSettings{Active: 8, Waiting: 128}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	for _, field := range []struct {
		name     string
		target   *int
		min, max int
	}{
		{"WEBPOLICY_LIST_ACTIVE", &out.Active, 0, 128}, {"WEBPOLICY_LIST_WAITING", &out.Waiting, 0, 2048},
	} {
		if text, ok := s.Lookup(field.name); ok {
			n, err := strconv.Atoi(text)
			if err != nil || n < field.min || n > field.max {
				return out, &config.FieldError{Field: field.name}
			}
			*field.target = n
		}
	}
	return out, nil
}

type Lists struct {
	writer interface {
		Write(http.ResponseWriter, any)
	}
	active, waiting chan struct{}
}

func NewLists(writer interface {
	Write(http.ResponseWriter, any)
}, cfg ListSettings) *Lists {
	return &Lists{writer: writer, active: make(chan struct{}, cfg.Active), waiting: make(chan struct{}, cfg.Waiting)}
}
func (l *Lists) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case l.active <- struct{}{}:
		return nil
	default:
	}
	select {
	case l.waiting <- struct{}{}:
	default:
		return context.DeadlineExceeded
	}
	defer func() { <-l.waiting }()
	select {
	case l.active <- struct{}{}:
		if err := ctx.Err(); err != nil {
			<-l.active
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Hold an instance slot before the repository materializes the full list.
// Waiting requests own no rows. Returning from Encode completes the last write.
func (l *Lists) WriteList(w http.ResponseWriter, r *http.Request, build func() any, unavailable any) {
	if cap(l.active) == 0 {
		l.writer.Write(w, build())
		return
	}
	if err := l.acquire(r.Context()); err != nil {
		transport.ReportResult(r.Context(), transport.Failure(err))
		l.writer.Write(w, unavailable)
		return
	}
	defer func() { <-l.active }()
	l.writer.Write(w, build())
}
