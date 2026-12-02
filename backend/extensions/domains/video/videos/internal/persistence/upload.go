package persistence

import (
	"context"
	"errors"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/videos/internal/publication"

	"github.com/reina0721/dokidoki/backend/contracts/infra/transaction"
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
	if errors.Is(err, mongo.ErrNoDocuments) {
		return "", 0, false, nil
	}
	return uuid, uid, err == nil, err
}

type UploaderProfiles interface {
	CheckUploader(context.Context, string) error
}

type Writer struct {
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
	if errors.Is(err, mongo.ErrNoDocuments) || (err == nil && uuid == "") {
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
		id, err = nextVideoID(tx, w.DB.Database())
		if err != nil {
			return err
		}

		document["videoId"], document["uploaderId"], document["uploaderUUID"] = id, uid, uuid
		_, err = w.DB.Database().Collection("videos").InsertOne(tx, document)
		return err
	})
	return id, err
}
