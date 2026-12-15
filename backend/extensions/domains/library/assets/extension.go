package assets

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/datastore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/quota"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/issue"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/store"
)

type AccountDirectory = api.AccountDirectory

type ImageInputs struct {
	Clock        clock.Source
	Random       io.Reader
	Objects      objectstore.Store
	Adapter      api.ImageAdapter
	Journal      api.Journal
	RuntimeCfg   runtimecfg.Reader
	Accounts     AccountDirectory
	Entitlements entitlement.Evaluator
}
type Avatar interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}

func BindAvatar(in ImageInputs) (avatar Avatar, err error) {
	return issue.Images{
		Objects:      in.Objects,
		Adapter:      in.Adapter,
		Journal:      in.Journal,
		Clock:        in.Clock,
		Random:       in.Random,
		UploadPolicy: quota.BindUploadPolicy(in.RuntimeCfg),
		Tier:         api.TierResolver{Accounts: in.Accounts, Entitlements: in.Entitlements},
	}, nil
}

type Covers struct {
	Group interface {
		GroupCover(context.Context, string) (string, string, error)
	}
	Video interface {
		VideoCover(context.Context, int64) (string, string, error)
	}
}

func BindCovers(in ImageInputs) (out Covers, err error) {
	svc := issue.Images{
		Objects:      in.Objects,
		Adapter:      in.Adapter,
		Journal:      in.Journal,
		Clock:        in.Clock,
		Random:       in.Random,
		UploadPolicy: quota.BindUploadPolicy(in.RuntimeCfg),
		Tier:         api.TierResolver{Accounts: in.Accounts, Entitlements: in.Entitlements},
	}
	return Covers{Group: svc, Video: svc}, nil
}

type Streams interface {
	ReserveFor(context.Context, int64, issue.Request) (string, error)
}
type StreamInputs struct {
	Objects      objectstore.Store
	Adapter      issue.StreamAdapter
	Journal      api.Journal
	Clock        clock.Source
	Random       io.Reader
	RuntimeCfg   runtimecfg.Reader
	Accounts     AccountDirectory
	Entitlements entitlement.Evaluator
}

func BindStreams(in StreamInputs) (stream Streams, err error) {
	return issue.Streams{
		Objects:      in.Objects,
		Adapter:      in.Adapter,
		Journal:      in.Journal,
		Clock:        in.Clock,
		Random:       in.Random,
		UploadPolicy: quota.BindUploadPolicy(in.RuntimeCfg),
		Tier:         api.TierResolver{Accounts: in.Accounts, Entitlements: in.Entitlements},
	}, nil
}

type PurposeInputs struct {
	Clock        clock.Source
	Random       io.Reader
	Objects      objectstore.Store
	ImageAdapter api.ImageAdapter
	Journal      api.Journal
	Enqueuer     jobs.Enqueuer
	RuntimeCfg   runtimecfg.Reader
	Accounts     AccountDirectory
	Entitlements entitlement.Evaluator
}

type PurposeOutputs struct {
	Purpose    api.PurposeSigner
	Processing api.ImageProcessorEnqueuer
}

func BindPurpose(in PurposeInputs) (out PurposeOutputs, err error) {
	svc := issue.PurposeUploads{
		Clock:        in.Clock,
		Random:       in.Random,
		Objects:      in.Objects,
		ImageAdapter: in.ImageAdapter,
		Journal:      in.Journal,
		Enqueuer:     in.Enqueuer,
		UploadPolicy: quota.BindUploadPolicy(in.RuntimeCfg),
		Tier:         api.TierResolver{Accounts: in.Accounts, Entitlements: in.Entitlements},
	}
	return PurposeOutputs{
		Purpose:    svc,
		Processing: svc,
	}, nil
}

type MultipartInputs struct {
	Store        datastore.Store
	Objects      objectstore.Store
	Enqueuer     jobs.Enqueuer
	RuntimeCfg   runtimecfg.Reader
	Accounts     AccountDirectory
	Entitlements entitlement.Evaluator
	Clock        clock.Source
	Random       io.Reader
}

func BindMultipart(in MultipartInputs) (mp api.MultipartManager, err error) {
	return issue.MultipartService{
		Clock:        in.Clock,
		Random:       in.Random,
		Store:        store.New(in.Store),
		Objects:      in.Objects,
		Enqueuer:     in.Enqueuer,
		UploadPolicy: quota.BindUploadPolicy(in.RuntimeCfg),
		Tier:         api.TierResolver{Accounts: in.Accounts, Entitlements: in.Entitlements},
	}, nil
}

type ImageWorkerInputs struct {
	Store        datastore.Store
	Objects      objectstore.Store
	Processor    mediaproc.Processor
	RuntimeCfg   runtimecfg.Reader
	Accounts     AccountDirectory
	Entitlements entitlement.Evaluator
	Clock        clock.Source
	Handlers     jobs.HandlerSink
}

func RegisterImageWorker(in ImageWorkerInputs) error {
	tier := api.TierResolver{Accounts: in.Accounts, Entitlements: in.Entitlements}
	st := store.New(in.Store).WithDirectUploadVerifier(in.Objects, quota.BindUploadPolicy(in.RuntimeCfg), tier)
	return in.Handlers.AddHandler(issue.ImageProcessHandlerWithQuota(st, in.Objects, in.Processor, in.Clock, quota.BindUploadPolicy(in.RuntimeCfg), tier))
}
