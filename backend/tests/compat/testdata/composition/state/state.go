// Package state is linked only by the isolated product-composition test.
package state

import (
	"context"
	"sync/atomic"
)

var Mode string
var Deliveries MailCapture

type MailCapture struct{ Count atomic.Int32 }

func (m *MailCapture) SendVerificationResult(context.Context, string, string, string) (string, error) {
	m.Count.Add(1)
	return "accepted", nil
}

type Route struct{ Owner, OperationOwner, Name, Key, ID string }

var Routes []Route

type Setup struct {
	Owner, ID       string
	Order, Suborder int
}

var Setups []Setup
