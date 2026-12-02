// Package transaction declares the synchronous transaction capability.
package transaction

import "context"

// Transactor invokes the operation with the driver's transaction context.
// Repositories nested inside the operation must use that exact context.
type Transactor interface {
	Within(context.Context, func(context.Context) error) error
}
