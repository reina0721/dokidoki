// Package httpmail submits a rendered letter once to an HTTP delivery service.
package httpmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mail"
	"github.com/reina0721/dokidoki/backend/contracts/infra/telemetry"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"io"
	"net"
	"net/http"
	addr "net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

type Settings struct {
	Endpoint, Token, From string
	Budget                dependency.Policy
}

func Load(ctx context.Context, s config.Section) (Settings, error) {
	var cfg Settings
	var err error
	cfg.Endpoint, _ = s.Lookup("MAIL_HTTP_ENDPOINT")
	cfg.Token, _ = s.Lookup("MAIL_HTTP_TOKEN")
	cfg.From, _ = s.Lookup("MAIL_FROM_ADDRESS")
	if cfg.Budget, err = dependency.LoadPolicy(s, "EMAIL_DELIVERY_DEPENDENCY_POLICY", ""); err != nil {
		return Settings{}, err
	}
	return cfg, ctx.Err()
}

type Inputs struct {
	Settings Settings
	Client   *http.Client
	Gates    dependency.Factory
	Observer telemetry.Observer
}
type sender struct {
	cfg      Settings
	client   *http.Client
	gate     dependency.Gate
	observer telemetry.Observer
}

func Bind(in Inputs) (result mail.Deliverer, err error) {
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "mail.deliver"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	var client *http.Client
	if in.Settings.Endpoint != "" {
		client, err = transport.SameOriginClient(in.Client, in.Settings.Endpoint)
		if err != nil {
			return nil, &config.FieldError{Field: "MAIL_HTTP_ENDPOINT"}
		}
		client.Jar = nil
		client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	return sender{in.Settings, client, gate, in.Observer}, nil
}

var failed = errors.New("mail delivery was not confirmed")

func (s sender) Deliver(ctx context.Context, m mail.RenderedMessage) (outcome mail.DeliveryOutcome, err error) {
	if s.observer != nil {
		var end func(error)
		ctx, end = s.observer.Start(ctx, "mail.deliver")
		start := time.Now()
		defer func() {
			state := "ok"
			var why error
			if err != nil {
				state = "error"
				why = failed
				if errors.Is(err, context.Canceled) {
					state = "canceled"
					why = context.Canceled
				} else if errors.Is(err, context.DeadlineExceeded) {
					state = "timeout"
					why = context.DeadlineExceeded
				}
			}
			s.observer.Record(ctx, telemetry.Sample{Signal: "mail.deliver", Operation: "send", Outcome: state, Duration: time.Since(start)})
			end(why)
		}()
	}
	if err = ctx.Err(); err != nil {
		return mail.PreSend, err
	}
	if s.client == nil || s.cfg.Token == "" || s.cfg.From == "" || m.Recipient == "" || m.Subject == "" || m.HTML == "" || strings.ContainsAny(s.cfg.From+m.Recipient+m.Subject, "\r\n") {
		return mail.PreSend, failed
	}
	if _, err = addr.ParseAddress(s.cfg.From); err != nil {
		return mail.PreSend, failed
	}
	if _, err = addr.ParseAddress(m.Recipient); err != nil || utf8.RuneCountInString(m.Subject) > 1000 {
		return mail.PreSend, failed
	}
	work, finish, err := dependency.Begin(ctx, s.gate)
	if err != nil {
		return mail.PreSend, err
	}
	defer func() { finish(err != nil && ctx.Err() == nil) }()
	body, _ := json.Marshal(struct {
		From    string `json:"from"`
		To      string `json:"to"`
		Subject string `json:"subject"`
		HTML    string `json:"html"`
	}{s.cfg.From, m.Recipient, m.Subject, m.HTML})
	req, err := http.NewRequestWithContext(work, http.MethodPost, s.cfg.Endpoint, bytes.NewReader(body))
	if err != nil {
		return mail.PreSend, failed
	}
	req.Header.Set("Authorization", "Bearer "+s.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := s.client.Do(req)
	if err != nil {
		cause := failed
		if work.Err() != nil {
			cause = work.Err()
		}
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" {
			return mail.PreSend, cause
		}
		return mail.Unknown, cause
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 && res.StatusCode < 500 {
		return mail.Rejected, failed
	}
	// A receipt confirms the broker accepted responsibility for this letter,
	// including an asynchronously queued submission. No retry is made here.
	if res.StatusCode != http.StatusAccepted && res.StatusCode != http.StatusOK {
		return mail.Unknown, failed
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 4097))
	var reply struct {
		Receipt string `json:"receipt"`
		State   string `json:"state"`
	}
	if err != nil || len(raw) > 4096 || json.Unmarshal(raw, &reply) != nil || reply.Receipt == "" || (reply.State != "accepted" && reply.State != "queued") {
		return mail.Unknown, failed
	}
	return mail.Accepted, nil
}
