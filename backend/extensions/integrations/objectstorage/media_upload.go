package objectstorage

import (
	"context"
	"net/http"

	configport "github.com/reina0721/dokidoki/backend/contracts/infra/config"
	"github.com/reina0721/dokidoki/backend/contracts/infra/dependency"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/api"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/imageupload"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/objectstorage/internal/videoupload"
)

type ImageUploadSettings = imageupload.Settings

func LoadImageUpload(ctx context.Context, s configport.Section) (ImageUploadSettings, error) {
	return imageupload.Load(ctx, s)
}

func ImageUploadSchemaSpec() runtimecfg.SchemaSpec {
	return imageupload.SchemaSpec()
}

type ImageUploadInputs struct {
	Settings   ImageUploadSettings
	Client     *http.Client
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func BindImageUpload(in ImageUploadInputs) (signer api.ImageSigner, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(imageupload.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "image.sign"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return imageupload.NewWithGate(in.Settings, in.Client, gate).WithRuntimeCfg(in.RuntimeCfg), nil
}

type VideoUploadSettings = videoupload.Settings

func LoadVideoUpload(ctx context.Context, s configport.Section) (VideoUploadSettings, error) {
	return videoupload.Load(ctx, s)
}

func VideoUploadSchemaSpec() runtimecfg.SchemaSpec {
	return videoupload.SchemaSpec()
}

type VideoUploadInputs struct {
	Settings   VideoUploadSettings
	Client     *http.Client
	Gates      dependency.Factory
	RuntimeCfg runtimecfg.Reader
	Schemas    runtimecfg.SchemaSink
}

func BindVideoUpload(in VideoUploadInputs) (reservations api.VideoReservations, err error) {
	if in.Schemas != nil {
		if err := in.Schemas.AddSchema(videoupload.SchemaSpec()); err != nil {
			return nil, err
		}
	}
	gate, err := dependency.Open(in.Gates, dependency.Descriptor{Purpose: "video.upload"}, in.Settings.Budget)
	if err != nil {
		return nil, err
	}
	return videoupload.NewWithGate(in.Settings, in.Client, gate).WithRuntimeCfg(in.RuntimeCfg), nil
}
