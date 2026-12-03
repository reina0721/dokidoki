package publication

import "github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/api"

type Submission = api.Submission
type Change = api.Change

const (
	Approve   = api.Approve
	Remove    = api.Remove
	Reconcile = api.Reconcile
)

type IndexSource = api.IndexSource
type ApplyIndex = api.ApplyIndex
type Store = api.PublicationStore

var (
	ErrActor   = api.ErrActor
	ErrVideoID = api.ErrVideoID
	ErrArchive = api.ErrArchive
)
