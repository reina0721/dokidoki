// Package docconn connects extension-private document stores to their routed
// document database pool while enforcing single-owner transaction isolation.
package docconn

import (
	"context"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Connection is an opaque reference to a consumer-scoped document pool publication.
// Embedding this interface in an unrelated type does not grant access to that publication.
type Connection interface{ connection() }

type connection struct {
	owner   string
	storeID string
	read    func() *mongo.Database
}

func (*connection) connection() {}

// New captures an unscoped publication function (used by internal tests and single-pool setup).
func New(read func() *mongo.Database) Connection { return &connection{read: read} }

// NewScoped captures a publication bound to a specific extension owner and physical [store.<id>].
func NewScoped(owner, storeID string, read func() *mongo.Database) Connection {
	return &connection{owner: owner, storeID: storeID, read: read}
}

// Database reads the current publication. Store implementations call it when
// executing an operation, so a failed start or released pool stays unavailable.
func Database(conn Connection) *mongo.Database {
	c, ok := conn.(*connection)
	if !ok || c == nil || c.read == nil {
		return nil
	}
	return c.read()
}

// Owner returns the extension manifest ID bound to conn.
func Owner(conn Connection) string {
	c, ok := conn.(*connection)
	if !ok || c == nil {
		return ""
	}
	return c.owner
}

// StoreID returns the physical store ID bound to conn.
func StoreID(conn Connection) string {
	c, ok := conn.(*connection)
	if !ok || c == nil {
		return ""
	}
	return c.storeID
}

// Independent returns a context detached from any foreign extension transaction
// ownership tag and MongoDB SessionContext so independent cross-extension store
// operations never inherit or collide with another extension's transaction.
func Independent(ctx context.Context) context.Context {
	return transaction.DetachOwner(mongo.NewSessionContext(ctx, nil))
}

type Preparation = struct {
	ID       string
	Order    int
	Suborder int
	Ensure   func(context.Context, Connection) error
}

type Preparations interface{ AddSetup(Preparation) error }
