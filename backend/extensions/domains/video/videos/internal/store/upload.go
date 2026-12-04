package store

import (
	"context"
	"strconv"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/fault"
	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"
	"github.com/reina0721/dokidoki/backend/extensions/internal/dbconn"

	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Subject = struct {
	UUID string
	UID  *int64
}

type Accounts interface {
	ProfileAccount(context.Context, Subject, string) (string, int64, error)
}

type AccountLookup struct{ Accounts Accounts }

func (l AccountLookup) LookupAccount(ctx context.Context, subject Subject, token string) (string, int64, bool, error) {
	uuid, uid, err := l.Accounts.ProfileAccount(ctx, subject, token)
	if fault.Is(err, mongo.ErrNoDocuments) {
		return "", 0, false, nil
	}
	return uuid, uid, err == nil, err
}

type UploaderProfiles interface {
	CheckUploader(context.Context, string) error
}

type AssetReferences interface {
	Attach(context.Context, string, string, string, string, string) error
	Mark(context.Context, string, string) error
}
type Writer struct {
	References AssetReferences
	IDs        interface {
		AllocateVideoID(context.Context) (int64, error)
	}
	Clock    clock.Source
	DB       Database
	Docs     Documents
	Tx       transaction.Transactor
	Accounts Accounts
	Profiles UploaderProfiles
}

func (w Writer) Actor(ctx context.Context, uid int64, token string) (string, error) {
	if token == "" {
		return "", publication.ErrActor
	}
	uuid, _, err := w.Accounts.ProfileAccount(ctx, Subject{UID: &uid}, token)
	if fault.Is(err, mongo.ErrNoDocuments) || (err == nil && uuid == "") {
		return "", publication.ErrActor
	}
	return uuid, err
}

func (w Writer) SaveVideoUpload(ctx context.Context, uid int64, token string, submission publication.Submission) (int64, error) {
	document, err := uploadDocument(submission)
	if err != nil {
		return 0, err
	}
	var id int64
	err = w.Tx.Within(ctx, func(tx context.Context) error {
		uuid, err := w.Actor(tx, uid, token)
		if err != nil {
			return err
		}
		id, err = w.IDs.AllocateVideoID(tx)
		if err != nil {
			return err
		}
		if id < 1 || id > maxVideoID || reservedVideoID(id) {
			return publication.ErrVideoID
		}

		document["videoId"], document["uploaderId"], document["uploaderUUID"] = id, uid, uuid
		_, err = dbconn.Database(w.DB).Collection("videos").InsertOne(tx, document)
		if err != nil || w.References == nil {
			return err
		}
		owner, entity := strconv.FormatInt(uid, 10), "video/"+strconv.FormatInt(id, 10)
		if err = w.References.Attach(tx, owner, "video-cover", entity, "cover", submission.Image); err != nil {
			return err
		}
		for i, part := range submission.Parts {
			if err = w.References.Attach(tx, owner, "video-stream", entity, "part/"+strconv.Itoa(i), part.Link); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}
