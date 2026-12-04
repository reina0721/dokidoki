package audit

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	port "github.com/reina0721/dokidoki/backend/contracts/infra/audit"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
)

func TestPreservesAlreadyReportedTransactionFailure(t *testing.T) {
	var logs bytes.Buffer
	provider := sinkFunc(func(context.Context, port.Fact) error {
		return errors.Join(port.ErrUnconfirmed, transaction.ErrCommitUnknown, errors.New("fixture-private-reason"))
	})
	rec, err := BindClock(RecorderInputs{Sink: provider, Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	if err != nil {
		t.Fatal(err)
	}
	err = port.Confirm(t.Context(), rec, port.Event{Action: port.Define("fixture.write"), Outcome: port.Succeeded})
	if err == nil || !errors.Is(err, port.ErrUnconfirmed) || err.Error() != port.ErrUnconfirmed.Error() || port.WriteFailure(err) != port.Unconfirmed || logs.Len() != 0 {
		t.Fatal("lost commit classification, unsafe error or duplicate alarm")
	}
}
