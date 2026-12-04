package media

import (
	"context"
	"time"
)

// ImageTicket is the identity and deadline committed by the asset owner before signing.
type ImageTicket struct {
	AssetName string
	ExpiresAt time.Time
}
type ImageIssuer interface {
	IssueImage(context.Context, ImageTicket) (string, error)
}

// UploadIntent carries durable business facts. A session destination is not a completed object.
type UploadIntent struct {
	ReservationID, Owner, Purpose string
	DeclaredBytes                 *int64
}
type Session struct{ Destination string }
type OpenSession func(context.Context, UploadIntent) (Session, error)

// TUSCreation retains the client's original wire representation only for this request.
type TUSCreation struct{ Length, Metadata string }
type ResumableUpload interface{ ForTUS(TUSCreation) OpenSession }
