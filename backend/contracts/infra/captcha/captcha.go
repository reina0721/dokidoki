// Package captcha defines the vendor-neutral human-verification challenge contract.
package captcha

import "context"

// VerifyRequest carries a client-submitted challenge token for server-side verification.
type VerifyRequest struct {
	Token      string
	RemotePeer string
	Action     string
}

// VerifyResult reports the server-side challenge verification decision.
type VerifyResult struct {
	Passed   bool
	Provider string
	Score    float64
	Reason   string
}

// Verifier validates human-verification tokens ("captcha.provider@1").
type Verifier interface {
	Verify(ctx context.Context, req VerifyRequest) (VerifyResult, error)
}
