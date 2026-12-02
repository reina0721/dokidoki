package contextfixture

import (
	"context"
	"encoding/hex"
	"errors"
	"net/http"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/kernel/operation"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Database interface{ Database() *mongo.Database }

func RegisterHTTP(routes transport.Routes, store Database, transactor transaction.Transactor) error {
	const id = "GET /test-extension"
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info, ok := operation.From(r.Context())
		deadline, timed := r.Context().Deadline()
		correlation, decodeErr := hex.DecodeString(info.CorrelationID)
		if !ok || info.Owner != "test-extension" || info.Name != id || decodeErr != nil || len(correlation) != 16 || !timed || time.Until(deadline) <= 0 || time.Until(deadline) > 20*time.Second {
			http.Error(w, "request metadata or deadline missing", http.StatusInternalServerError)
			return
		}
		db := store.Database()
		err := transactor.Within(r.Context(), func(tx context.Context) error {
			if got, ok := operation.From(tx); !ok || got != info || mongo.SessionFromContext(tx) == nil {
				return errors.New("missing transaction session or operation")
			}
			if actual, ok := tx.Deadline(); !ok || !actual.Equal(deadline) {
				return errors.New("transaction deadline changed")
			}
			return db.Collection("sequence-values").FindOne(tx, bson.M{"_id": "video"}).Err()
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	})
	return routes.AddRoute(transport.Route{ID: id, Method: "GET", Path: "/test-extension", OperationOwner: "test-extension", OperationName: id, Handle: h})
}
