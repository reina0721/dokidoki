// Package state is linked only by the isolated product-composition test.
package state

import (
	"context"
	"sync/atomic"
)

var Mode string
var Deliveries MailCapture

type MailCapture struct{ Count atomic.Int32 }

type Message = struct{ Recipient, Subject, HTML string }
type Receipt = struct{ Stage string }

func (m *MailCapture) Deliver(context.Context, Message) (Receipt, error) {
	m.Count.Add(1)
	return Receipt{"accepted"}, nil
}

type Route struct{ Owner, OperationOwner, Name, Key, ID string }

var Routes []Route

type Setup struct {
	Owner, ID       string
	Order, Suborder int
}

var Setups []Setup
