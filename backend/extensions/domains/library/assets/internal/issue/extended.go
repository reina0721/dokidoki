package issue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/clock"
	"github.com/reina0721/dokidoki/backend/contracts/infra/entropy"
	"github.com/reina0721/dokidoki/backend/contracts/infra/jobs"
	"github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
	"github.com/reina0721/dokidoki/backend/contracts/infra/objectstore"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/api"
	"github.com/reina0721/dokidoki/backend/extensions/domains/library/assets/internal/naming"
)

const JobKindProcessImage = "assets.process_image"

func validPurpose(purpose string) bool {
	switch purpose {
	case "avatar", "profile-banner", "video-cover", "group-cover", "favorite-cover",
		"circle-icon", "circle-banner", "circle-image", "topic-cover", "banner-image", "watermark-image",
		"moment-image", "moment-live-video", "article-cover", "article-image",
		"comment-image", "collection-cover", "subtitle-file", "video-stream",
		"data-export", "studio-report", "appeal-evidence", "copyright-evidence":
		return true
	default:
		return false
	}
}

func isImagePurpose(purpose string) bool {
	switch purpose {
	case "avatar", "profile-banner", "video-cover", "group-cover", "favorite-cover",
		"circle-icon", "circle-banner", "circle-image", "topic-cover", "banner-image", "watermark-image",
		"moment-image", "article-cover", "article-image", "comment-image", "collection-cover":
		return true
	default:
		return false
	}
}

type PurposeUploads struct {
	Clock        clock.Source
	Random       io.Reader
	Objects      objectstore.Store
	ImageAdapter api.ImageAdapter
	Journal      api.Journal
}

func (p PurposeUploads) SignDirectUpload(ctx context.Context, owner, purpose, contentType string, maxBytes int64) (api.DirectUploadGrant, error) {
	if owner == "" || !validPurpose(purpose) {
		return api.DirectUploadGrant{}, errors.New("invalid upload owner or purpose")
	}
	now := clock.Now(p.Clock).UTC()
	ttl := 660 * time.Second
	expiry := now.Add(ttl)
	safeOwner := strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-").Replace(owner)
	name, err := naming.Name(purpose+"-"+safeOwner, now, entropy.Reader(p.Random))
	if err != nil {
		return api.DirectUploadGrant{}, err
	}
	var declared *int64
	if maxBytes > 0 {
		declared = &maxBytes
	}
	r := api.Reservation{ID: name, Name: name, Owner: owner, Purpose: purpose, DeclaredBytes: declared, Created: now, Expires: expiry}
	if err := p.Journal.Reserve(ctx, r); err != nil {
		return api.DirectUploadGrant{}, err
	}
	var grant api.DirectUploadGrant
	var signErr error
	if p.Objects != nil {
		pg, err := p.Objects.PresignPut(ctx, objectstore.PresignInput{
			Key:         name,
			Expires:     ttl,
			ContentType: contentType,
			MaxBytes:    maxBytes,
		})
		signErr = err
		if err == nil {
			grant = api.DirectUploadGrant{
				AssetKey:  name,
				UploadURL: pg.URL,
				Method:    pg.Method,
				Headers:   pg.Headers,
				ExpiresAt: pg.ExpiresAt.UnixMilli(),
			}
			if grant.Method == "" {
				grant.Method = "PUT"
			}
		}
	} else if p.ImageAdapter != nil && isImagePurpose(purpose) {
		if err := p.ImageAdapter.CheckImage(ctx); err != nil {
			signErr = err
		} else {
			dest, err := p.ImageAdapter.SignImage(ctx, name, expiry)
			signErr = err
			if err == nil {
				grant = api.DirectUploadGrant{
					AssetKey:  name,
					UploadURL: dest,
					Method:    "POST",
					ExpiresAt: expiry.UnixMilli(),
				}
			}
		}
	} else {
		signErr = objectstore.ErrUnavailable
	}
	issued := signErr == nil && grant.UploadURL != ""
	if err := finish(ctx, p.Journal, r.ID, issued); err != nil {
		return api.DirectUploadGrant{}, err
	}
	if signErr != nil {
		return api.DirectUploadGrant{}, signErr
	}
	return grant, nil
}

type MultipartService struct {
	Clock    clock.Source
	Random   io.Reader
	Store    api.MultipartStore
	Objects  objectstore.Store
	Enqueuer jobs.Enqueuer
}

func (m MultipartService) InitMultipart(ctx context.Context, owner, purpose, contentType string, declaredBytes int64) (api.MultipartSession, error) {
	if owner == "" || !validPurpose(purpose) {
		return api.MultipartSession{}, errors.New("invalid multipart upload owner or purpose")
	}
	if declaredBytes <= 0 {
		return api.MultipartSession{}, api.ErrInvalidByteCount
	}
	if m.Objects == nil {
		return api.MultipartSession{}, objectstore.ErrUnavailable
	}
	now := clock.Now(m.Clock).UTC()
	expiry := now.Add(6 * time.Hour)
	safeOwner := strings.NewReplacer("/", "-", "\\", "-", "?", "-", "#", "-").Replace(owner)
	key, err := naming.Name(purpose+"-"+safeOwner, now, entropy.Reader(m.Random))
	if err != nil {
		return api.MultipartSession{}, err
	}
	uploadID, err := entropy.UUIDv7At(entropy.Reader(m.Random), now)
	if err != nil {
		return api.MultipartSession{}, err
	}
	r := api.Reservation{ID: key, Name: key, Owner: owner, Purpose: purpose, DeclaredBytes: &declaredBytes, Created: now, Expires: expiry}
	if err := m.Store.Reserve(ctx, r); err != nil {
		return api.MultipartSession{}, err
	}
	initRes, initErr := m.Objects.InitMultipart(ctx, key, contentType)
	if err := finish(ctx, m.Store, r.ID, initErr == nil && initRes.UploadID != ""); err != nil {
		return api.MultipartSession{}, err
	}
	if initErr != nil {
		return api.MultipartSession{}, initErr
	}
	if err := m.Store.CreateMultipartSession(ctx, api.MultipartSessionRecord{
		UploadID:         uploadID,
		ProviderUploadID: initRes.UploadID,
		ObjectKey:        key,
		Owner:            owner,
		Purpose:          purpose,
		ContentType:      contentType,
		DeclaredBytes:    declaredBytes,
		Status:           "open",
		CreatedAt:        now,
		ExpiresAt:        expiry,
	}); err != nil {
		return api.MultipartSession{}, err
	}
	return api.MultipartSession{
		UploadID:  uploadID,
		AssetKey:  key,
		Purpose:   purpose,
		ExpiresAt: expiry.UnixMilli(),
	}, nil
}

func (m MultipartService) PresignPart(ctx context.Context, owner, uploadID string, partNumber int32) (api.PartGrant, error) {
	if partNumber < 1 || partNumber > 10000 {
		return api.PartGrant{}, errors.New("partNumber must be between 1 and 10000")
	}
	if m.Objects == nil {
		return api.PartGrant{}, objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return api.PartGrant{}, err
	}
	if !found || sess.Status != "open" {
		return api.PartGrant{}, objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return api.PartGrant{}, objectstore.ErrOwnershipMismatch
	}
	grant, err := m.Objects.PresignUploadPart(ctx, sess.ObjectKey, sess.ProviderUploadID, partNumber, 30*time.Minute)
	if err != nil {
		return api.PartGrant{}, err
	}
	method := grant.Method
	if method == "" {
		method = "PUT"
	}
	return api.PartGrant{
		PartNumber: partNumber,
		UploadURL:  grant.URL,
		Method:     method,
		Headers:    grant.Headers,
		ExpiresAt:  grant.ExpiresAt.UnixMilli(),
	}, nil
}

type imageJobPayload struct {
	AssetKey string `json:"assetKey"`
	Owner    string `json:"owner"`
	Purpose  string `json:"purpose"`
}

func (m MultipartService) CompleteMultipart(ctx context.Context, owner, uploadID string, parts []api.CompletedPartInput) (api.CompletedUpload, error) {
	if m.Objects == nil {
		return api.CompletedUpload{}, objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return api.CompletedUpload{}, err
	}
	if !found || sess.Status != "open" {
		return api.CompletedUpload{}, objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return api.CompletedUpload{}, objectstore.ErrOwnershipMismatch
	}
	converted := make([]objectstore.CompletedPart, 0, len(parts))
	for _, p := range parts {
		converted = append(converted, objectstore.CompletedPart{PartNumber: p.PartNumber, ETag: p.ETag})
	}
	info, err := m.Objects.CompleteMultipart(ctx, sess.ObjectKey, sess.ProviderUploadID, converted)
	if err != nil {
		return api.CompletedUpload{}, err
	}
	if _, err := m.Store.MarkMultipartStatus(ctx, uploadID, "open", "completed"); err != nil {
		return api.CompletedUpload{}, err
	}
	if isImagePurpose(sess.Purpose) && m.Enqueuer != nil {
		payload, _ := json.Marshal(imageJobPayload{AssetKey: sess.ObjectKey, Owner: sess.Owner, Purpose: sess.Purpose})
		// Best-effort async derivative generation; raw asset remains usable immediately.
		_, _ = m.Enqueuer.Enqueue(ctx, jobs.Request{
			Queue:     jobs.QueueMedia,
			Kind:      JobKindProcessImage,
			DedupeKey: "imgproc:" + sess.ObjectKey,
			Payload:   payload,
		})
	}
	return api.CompletedUpload{
		UploadID: uploadID,
		AssetKey: sess.ObjectKey,
		ETag:     info.ETag,
		Size:     info.Size,
	}, nil
}

func (m MultipartService) AbortMultipart(ctx context.Context, owner, uploadID string) error {
	if m.Objects == nil {
		return objectstore.ErrUnavailable
	}
	sess, found, err := m.Store.FindMultipartSession(ctx, uploadID)
	if err != nil {
		return err
	}
	if !found || sess.Status != "open" {
		return objectstore.ErrNotFound
	}
	if sess.Owner != owner {
		return objectstore.ErrOwnershipMismatch
	}
	if err := m.Objects.AbortMultipart(ctx, sess.ObjectKey, sess.ProviderUploadID); err != nil {
		return err
	}
	_, err = m.Store.MarkMultipartStatus(ctx, uploadID, "open", "aborted")
	return err
}

// ImageProcessHandler handles async image derivative generation (EXIF orientation, BlurHash, AVIF/WebP).
func ImageProcessHandler(st api.MetadataStore, objects objectstore.Store, proc mediaproc.Processor, clk clock.Source) jobs.HandlerSpec {
	return jobs.HandlerSpec{
		ID:    "assets.process-image",
		Queue: jobs.QueueMedia,
		Kind:  JobKindProcessImage,
		Lease: 5 * time.Minute,
		Handle: func(ctx context.Context, job jobs.JobContext) error {
			if objects == nil || proc == nil {
				return mediaproc.ErrUnavailable
			}
			var p imageJobPayload
			if err := json.Unmarshal(job.Payload, &p); err != nil {
				return fmt.Errorf("decode image job payload: %w", err)
			}
			workDir, err := os.MkdirTemp("", "dokidoki-imgproc-*")
			if err != nil {
				return err
			}
			defer func() {
				// Best-effort temp scratch cleanup after image job exits.
				_ = os.RemoveAll(workDir)
			}()
			got, err := objects.GetObject(ctx, objectstore.GetInput{Key: p.AssetKey})
			if err != nil {
				return err
			}
			inPath := filepath.Join(workDir, "source")
			f, err := os.Create(inPath)
			if err != nil {
				_ = got.Body.Close() // Closing unread stream before returning file-create error.
				return err
			}
			_, copyErr := io.Copy(f, got.Body)
			closeBodyErr := got.Body.Close()
			closeFileErr := f.Close()
			if copyErr != nil || closeBodyErr != nil || closeFileErr != nil {
				return errors.Join(copyErr, closeBodyErr, closeFileErr)
			}
			outDir := filepath.Join(workDir, "out")
			if err := os.MkdirAll(outDir, 0o700); err != nil {
				return err
			}
			res, err := proc.ProcessImage(ctx, mediaproc.ImageRequest{
				InputPath: inPath,
				OutputDir: outDir,
				Sizes: []mediaproc.ImageSizeSpec{
					{Preset: "thumb", MaxWidth: 400, MaxHeight: 400, Format: "webp", Quality: 80},
					{Preset: "medium", MaxWidth: 1280, MaxHeight: 1280, Format: "webp", Quality: 82},
					{Preset: "large", MaxWidth: 2048, MaxHeight: 2048, Format: "avif", Quality: 75},
				},
			})
			if err != nil {
				return err
			}
			variants := make([]api.ImageVariantRecord, 0, len(res.Variants))
			for _, v := range res.Variants {
				vf, err := os.Open(v.Path)
				if err != nil {
					return err
				}
				key := fmt.Sprintf("variants/%s/%s.%s", p.AssetKey, v.Preset, v.Format)
				ct := "image/" + v.Format
				_, putErr := objects.PutObject(ctx, objectstore.PutInput{
					Key:          key,
					Body:         vf,
					Size:         v.Bytes,
					ContentType:  ct,
					CacheControl: "public, max-age=31536000, immutable",
				})
				closeErr := vf.Close()
				if putErr != nil || closeErr != nil {
					return errors.Join(putErr, closeErr)
				}
				variants = append(variants, api.ImageVariantRecord{
					Preset: v.Preset,
					Format: v.Format,
					Width:  v.Width,
					Height: v.Height,
					Key:    key,
					Bytes:  v.Bytes,
				})
			}
			return st.UpsertMetadata(ctx, api.AssetMetadata{
				AssetKey:  p.AssetKey,
				Owner:     p.Owner,
				Purpose:   p.Purpose,
				Width:     res.Width,
				Height:    res.Height,
				BlurHash:  res.BlurHash,
				Status:    "ready",
				Variants:  variants,
				UpdatedAt: clock.Now(clk).UnixMilli(),
			})
		},
	}
}
