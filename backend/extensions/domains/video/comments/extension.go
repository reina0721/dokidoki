package comments

import (
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/transport"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/discussion"
	"github.com/reina0721/dokidoki/backend/extensions/domains/video/comments/internal/httpapi"
)

type PageReader = api.PageReader
type WriteStore = discussion.Store
type RouteInputs struct {
	Routes        transport.Routes
	Store         WriteStore
	Page          PageReader
	Accounts      discussion.Accounts
	PostingAuthor discussion.Videos
	Blocking      discussion.Blocking
	Validation    httpapi.Validator
	Guard         httpapi.Guard
	Cookies       httpapi.Cookies
	JSON          httpapi.JSON
	Admission     admission.Policy
}

func RegisterStoreHTTP(in RouteInputs) error {
	svc := discussion.Service{Store: in.Store, Read: in.Page, Accounts: in.Accounts, Videos: in.PostingAuthor, Blocking: in.Blocking, Admission: in.Admission, Validation: in.Validation}
	return httpapi.Register(in.Routes, svc, in.Validation, in.Guard, in.Cookies, in.JSON)
}
