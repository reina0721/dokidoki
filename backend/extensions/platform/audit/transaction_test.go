package audit

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

type labeled struct{}

func (labeled) Error() string               { return "fixture-private-driver-reason" }
func (labeled) HasErrorLabel(s string) bool { return s == "UnknownTransactionCommitResult" }
func TestPreservesAlreadyReportedTransactionFailure(t *testing.T) {
	var logs bytes.Buffer
	provider := sinkFunc(func(context.Context, port.Fact) error { return errors.Join(port.ErrUnconfirmed, labeled{}) })
	rec, err := Register(provider, slog.New(slog.NewTextHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	err = port.Confirm(t.Context(), rec, port.Event{Action: port.Define("fixture.write"), Outcome: port.Succeeded})
	if err == nil || !errors.Is(err, port.ErrUnconfirmed) || err.Error() != port.ErrUnconfirmed.Error() || port.WriteFailure(err) != port.Unconfirmed || logs.Len() != 0 {
		t.Fatal("lost driver label, unsafe error or duplicate alarm")
	}
}
