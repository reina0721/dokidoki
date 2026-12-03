package profile

import (
	"errors"
	"github.com/reina0721/dokidoki/backend/contracts/infra/audit"
)

var ErrMissing = errors.New("profile does not exist")

// Fields preserves the difference between an omitted field, null and a zero value.
type Fields = map[string]any

type Visibility = struct{ Blocked, ByOther, Hidden bool }

type Code uint8

const (
	Unknown Code = iota
	EditPrepared
	SelfCredentialsMissing
	SelfSessionDenied
	SelfReadFailed
	SelfRead
	BootstrapHintMissing
	BootstrapHintDenied
	BootstrapReadFailed
	BootstrapRead
	PublicReadFailed
	MutuallyBlocked
	ViewerBlockedSubject
	PublicRead
	InvalidUID
	ExistsFailed
	ProfileExists
	ProfileMissing
	InvalidNameLength
	InvalidName
	NameLookupFailed
	NameAvailable
	NameTaken
	InvalidPatch
	UpdateNameUnavailable
	UpdateNameLookupFailed
	InvalidNickname
	SignatureTooLong
	UpdateSessionDenied
	UpdateFailed
	ProfileUpdated
	MissingSettingsSession
	SettingsSessionDenied
	SettingsReadFailed
	SettingsRead
	MissingSettingsWriter
	SettingsWriterDenied
	InvalidSettings
	SettingsOriginDenied
	SettingsWriteFailed
	SettingsUpdated
	InvalidSort
	InvalidPage
	ReviewReadFailed
	ReviewsRead
	ApprovalFailed
	Approved
	ClearSubjectMissing
	ClearNameGenerationFailed
	ClearWriteFailed
	Cleared
	InvalidEditName
	EditNameCheckFailed
	EditNameUnavailable
	EditSubjectMissing
	EditFailed
	Edited
	RotationFailed
	Rotated
)

// Outcome carries a document, a review page, a visibility decision or a rotation count.
type Outcome struct {
	RefreshUID  *int64
	RefreshHint string
	Code        Code
	Disposition audit.Outcome
	Cause       error `json:"-"`
	Document    Fields
	Visibility  *Visibility
	Rows        []Fields
	Count       int64
	BlockedOnly bool
}
