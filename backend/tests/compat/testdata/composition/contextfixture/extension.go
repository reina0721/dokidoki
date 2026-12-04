package contextfixture

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/site/contextfixture/internal/store"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
)

func RegisterHTTP(routes transport.Routes, conn dbconn.Connection, transactor transaction.Transactor) error {
	const id = "GET /test-extension"
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info, ok := operation.From(r.Context())
		deadline, timed := r.Context().Deadline()
		correlation, decodeErr := hex.DecodeString(info.CorrelationID)
		if !ok || info.Owner != "test-extension" || info.Name != id || decodeErr != nil || len(correlation) != 16 || !timed || time.Until(deadline) <= 0 || time.Until(deadline) > 20*time.Second {
			http.Error(w, "request metadata or deadline missing", http.StatusInternalServerError)
			return
		}
		err := transactor.Within(r.Context(), func(tx context.Context) error {
			if got, ok := operation.From(tx); !ok || got != info {
				return errors.New("missing transaction session or operation")
			}
			if actual, ok := tx.Deadline(); !ok || !actual.Equal(deadline) {
				return errors.New("transaction deadline changed")
			}
			return store.CheckTransaction(tx, conn)
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
	return routes.AddRoute(transport.Route{ID: id, Method: "GET", Path: "/test-extension", OperationOwner: "test-extension", OperationName: id, Handle: h})
}
