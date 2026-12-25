package mediaedge

import (
	"net/http"

	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entitlement"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/contracts/infra/runtimecfg"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/mediaedge/internal/httpapi"
)

type HTTPInputs struct {
	Auth         httpapi.Guard
	Responder    transport.Responder
	Multipart    httpapi.MultipartManager
	Metadata     httpapi.MetadataReader
	Objects      objectstore.Store
	LocalTokens  httpapi.LocalTokens
	Admission    admission.Policy
	RuntimeCfg   runtimecfg.Reader
	Accounts     httpapi.AccountDirectory
	Entitlements entitlement.Evaluator
	Routes       transport.Routes
}

func RegisterHTTP(in HTTPInputs) error {
	h := httpapi.NewHandler(in.Auth, in.Responder, in.Multipart, in.Metadata, in.Objects, in.LocalTokens, in.Admission).
		WithRuntimeConfig(in.RuntimeCfg).
		WithTierResolvers(in.Accounts, in.Entitlements)
	routes := []transport.Route{
		{ID: "GET /api/v1/media/upload-policy", Method: http.MethodGet, Path: "/api/v1/media/upload-policy", OperationOwner: "domains.mediaedge.http", OperationName: "get effective upload policy", Handle: h.GetUploadPolicy()},
		{ID: "POST /api/v1/media/multipart-uploads", Method: http.MethodPost, Path: "/api/v1/media/multipart-uploads", OperationOwner: "domains.mediaedge.http", OperationName: "init multipart upload", Handle: h.InitMultipart()},
		{ID: "GET /api/v1/media/multipart-uploads/{uploadId}", Method: http.MethodGet, Path: "/api/v1/media/multipart-uploads/{uploadId}", OperationOwner: "domains.mediaedge.http", OperationName: "get multipart upload status", Handle: h.GetMultipartStatus()},
		{ID: "POST /api/v1/media/multipart-uploads/{uploadId}/parts", Method: http.MethodPost, Path: "/api/v1/media/multipart-uploads/{uploadId}/parts", OperationOwner: "domains.mediaedge.http", OperationName: "presign multipart part", Handle: h.PresignPart()},
		{ID: "POST /api/v1/media/multipart-uploads/{uploadId}/parts/batch", Method: http.MethodPost, Path: "/api/v1/media/multipart-uploads/{uploadId}/parts/batch", OperationOwner: "domains.mediaedge.http", OperationName: "presign multipart parts batch", Handle: h.PresignPartsBatch()},
		{ID: "POST /api/v1/media/multipart-uploads/{uploadId}/complete", Method: http.MethodPost, Path: "/api/v1/media/multipart-uploads/{uploadId}/complete", OperationOwner: "domains.mediaedge.http", OperationName: "complete multipart upload", Handle: h.CompleteMultipart()},
		{ID: "DELETE /api/v1/media/multipart-uploads/{uploadId}", Method: http.MethodDelete, Path: "/api/v1/media/multipart-uploads/{uploadId}", OperationOwner: "domains.mediaedge.http", OperationName: "abort multipart upload", Handle: h.AbortMultipart()},
		{ID: "PUT /api/v1/media/direct/{token}", Method: http.MethodPut, Path: "/api/v1/media/direct/{token}", OperationOwner: "domains.mediaedge.http", OperationName: "direct local upload", Streaming: true, Handle: h.DirectUpload()},
		{ID: "GET /api/v1/media/objects/{token}", Method: http.MethodGet, Path: "/api/v1/media/objects/{token}", OperationOwner: "domains.mediaedge.http", OperationName: "signed local object download", Streaming: true, Handle: h.DownloadObject()},
		{ID: "GET /api/v1/media/assets/{assetKey}", Method: http.MethodGet, Path: "/api/v1/media/assets/{assetKey}", OperationOwner: "domains.mediaedge.http", OperationName: "get asset metadata", Handle: h.GetAssetMetadata()},
		{ID: "GET /api/v1/admin/media/preview", Method: http.MethodGet, Path: "/api/v1/admin/media/preview", OperationOwner: "domains.mediaedge.http", OperationName: "admin preview stored media asset", Streaming: true, Handle: h.AdminPreviewAsset()},
	}
	for _, r := range routes {
		if err := in.Routes.AddRoute(r); err != nil {
			return err
		}
	}
	return nil
}
