package folders

import (
	"context"
	"github.com/reina0721/dokidoki/backend/contracts/infra/admission"
	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/favorites/api"
	"unicode/utf16"
)

type Subject = struct {
	UUID string
	UID  *int64
}
type Outcome uint8

const (
	TitleInvalid Outcome = iota
	SessionRejected
	FieldInvalid
	OriginRejected
	StoreFailed
	Created
	ListFailed
	Listed
)

type Creation struct {
	Outcome Outcome
	Folder  *api.Folder
}
type Listing struct {
	Outcome Outcome
	Folders []api.Folder
}

type Accounts interface {
	ValidSession(context.Context, Subject, string) (bool, error)
}
type Folders = api.Repository
type Service struct {
	Clock    clock.Source
	Policy   admission.Policy
	Store    Folders
	Accounts Accounts
}

func (s Service) signed(ctx context.Context, uid int64, token string) bool {
	ok, err := s.Accounts.ValidSession(ctx, Subject{UID: &uid}, token)
	return err == nil && ok
}
func (s Service) CreateFolder(ctx context.Context, uid int64, token string, fields map[string]any) Creation {
	title, _ := fields["favoritesTitle"].(string)
	if title == "" || len(utf16.Encode([]rune(title))) >= 200 {
		return Creation{Outcome: TitleInvalid}
	}
	if !s.signed(ctx, uid, token) {
		return Creation{Outcome: SessionRejected}
	}
	now := clock.Now(s.Clock).UnixMilli()
	input := api.NewFolder{Creator: uid, At: now, Title: title}
	for _, field := range []struct {
		key string
		out *api.OptionalText
	}{{"favoritesCover", &input.Cover}, {"favoritesBio", &input.Bio}} {
		if v, ok := fields[field.key]; ok {
			field.out.Present = true
			if v != nil {
				text, valid := v.(string)
				if !valid {
					return Creation{Outcome: FieldInvalid}
				}
				field.out.Value = &text
			}
		}
	}
	if v := fields["favoritesVisibility"]; v != nil {
		n, ok := v.(float64)
		if !ok {
			return Creation{Outcome: FieldInvalid}
		}
		input.Visibility = &n
	}
	if !admission.AllowOrigin(ctx, s.Policy, admission.Guarded) {
		return Creation{Outcome: OriginRejected}
	}
	row, err := s.Store.Save(ctx, input)
	if err != nil {
		return Creation{Outcome: StoreFailed}
	}
	return Creation{Outcome: Created, Folder: row}
}
