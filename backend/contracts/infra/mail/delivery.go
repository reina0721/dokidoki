// Package mail describes one submission of an already rendered message.
package mail

import "context"

type RenderedMessage struct{ Recipient, Subject, HTML string }
type DeliveryOutcome string

const (
	PreSend  DeliveryOutcome = "pre_send"
	Rejected DeliveryOutcome = "rejected"
	Accepted DeliveryOutcome = "accepted"
	Unknown  DeliveryOutcome = "unknown"
)

type Deliverer interface {
	Deliver(context.Context, RenderedMessage) (DeliveryOutcome, error)
}
