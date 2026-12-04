package protocolprobe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/reina0721/dokidoki/backend/contracts/infra/media"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Query = struct{ Keyword string }
type Candidates = struct{ IDs []int64 }
type Projection = struct {
	VideoID                            int64
	Title, Description, Category, Tags json.RawMessage
}
type Search interface {
	Enabled() bool
	Candidates(context.Context, Query) (Candidates, error)
}
type Index interface {
	Enabled() bool
	Publish(context.Context, Projection) error
	Delete(context.Context, int64) error
}

func checkIndex(ctx context.Context, reader Search, writer Index) error {
	if !reader.Enabled() || !writer.Enabled() {
		return errors.New("index disabled")
	}
	search := func(want ...int64) error {
		result, err := reader.Candidates(ctx, Query{Keyword: "matrix"})
		got := result.IDs
		if err != nil {
			return err
		}
		if got == nil || !slices.Equal(got, want) {
			return fmt.Errorf("search got %v, want %v", got, want)
		}
		return nil
	}
	if err := search(); err != nil {
		return err
	}
	if err := writer.Publish(ctx, Projection{VideoID: 17, Title: json.RawMessage(`"matrix"`)}); err != nil {
		return err
	}
	if err := search(17); err != nil {
		return err
	}
	if err := writer.Delete(ctx, 17); err != nil {
		return err
	}
	return search()
}

func Register(out spi.UnitSink, c *http.Client, images media.ImageIssuer, stream media.ResumableUpload, reader Search, writer Index) error {
	return out.Add(host.Unit{ID: "integrations.protocolprobe.run", Start: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		if c.Timeout != 0 {
			return errors.New("provider changed the client timeout")
		}
		base := os.Getenv("LOCAL_UPSTREAM")
		mode := os.Getenv("MEDIA_SCENARIO")
		open := stream.ForTUS(media.TUSCreation{Length: "8", Metadata: "name ZmlsZQ=="})
		intent := media.UploadIntent{ReservationID: "protocol-probe", Owner: "17", Purpose: "video-stream"}
		if mode == "untrusted-tls" {
			if _, err := open(ctx, intent); err == nil || !strings.Contains(err.Error(), "certificate") {
				return fmt.Errorf("untrusted TLS: %w", err)
			}
			fmt.Println("observed", mode)
			return nil
		}
		imageCtx, cancel := context.WithTimeout(ctx, timeout(mode))
		ticket := media.ImageTicket{AssetName: fmt.Sprintf("avatar-17-%032x-%d", 17, time.Now().UnixMilli()), ExpiresAt: time.Now().UTC().Add(660 * time.Second)}
		url, imageErr := images.IssueImage(imageCtx, ticket)
		cancel()
		streamCtx, cancel := context.WithTimeout(ctx, timeout(mode))
		grant, streamErr := open(streamCtx, intent)
		loc := grant.Destination
		cancel()
		switch mode {
		case "success":
			if err := checkIndex(ctx, reader, writer); err != nil {
				return err
			}
			if imageErr != nil || url != base+"/direct" || streamErr != nil || loc != base+"/upload" {
				return fmt.Errorf("success results: %v %v", imageErr, streamErr)
			}
		case "refused":
			if imageErr == nil || imageErr.Error() != "Images direct upload unavailable" || streamErr == nil || streamErr.Error() != "stream upload location unavailable" || url != "" || loc != "" {
				return errors.New("refusal shape changed")
			}
		case "slow":
			if !errors.Is(imageErr, context.DeadlineExceeded) || !errors.Is(streamErr, context.DeadlineExceeded) {
				return errors.New("deadline did not propagate")
			}
		default:
			return errors.New("unknown media scenario")
		}
		fmt.Println("observed", mode)
		return nil
	}})
}
func timeout(mode string) time.Duration {
	if mode == "slow" {
		return 800 * time.Millisecond
	}
	return 5 * time.Second
}
