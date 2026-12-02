package protocolprobe

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/spi"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

type Avatar interface {
	AvatarUpload(context.Context, int64) (string, string, error)
}
type Stream interface {
	Create(context.Context, string, string) (string, error)
}

type Search interface {
	Enabled() bool
	Search(context.Context, string) ([]int64, error)
}
type Index interface {
	Enabled() bool
	Put(context.Context, int64, map[string]any) error
	Delete(context.Context, int64) error
}

func checkIndex(ctx context.Context, reader Search, writer Index) error {
	if !reader.Enabled() || !writer.Enabled() {
		return errors.New("index disabled")
	}
	search := func(want ...int64) error {
		got, err := reader.Search(ctx, "matrix")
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
	if err := writer.Put(ctx, 17, map[string]any{"kvid": 17, "title": "matrix"}); err != nil {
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

func Register(out spi.UnitSink, c *http.Client, images Avatar, stream Stream, reader Search, writer Index) error {
	return out.Add(host.Unit{ID: "integrations.protocolprobe.run", Start: func(ctx context.Context, _ host.ResourceScope, _ host.TaskScope) error {
		if c.Timeout != 0 {
			return errors.New("provider changed the client timeout")
		}
		base := os.Getenv("LOCAL_UPSTREAM")
		mode := os.Getenv("MEDIA_SCENARIO")
		if mode == "untrusted-tls" {
			if _, err := stream.Create(ctx, "8", "name ZmlsZQ=="); err == nil || !strings.Contains(err.Error(), "certificate") {
				return fmt.Errorf("untrusted TLS: %w", err)
			}
			fmt.Println("observed", mode)
			return nil
		}
		imageCtx, cancel := context.WithTimeout(ctx, timeout(mode))
		url, id, imageErr := images.AvatarUpload(imageCtx, 17)
		cancel()
		streamCtx, cancel := context.WithTimeout(ctx, timeout(mode))
		loc, streamErr := stream.Create(streamCtx, "8", "name ZmlsZQ==")
		cancel()
		switch mode {
		case "success":
			if err := checkIndex(ctx, reader, writer); err != nil {
				return err
			}
			if imageErr != nil || url != base+"/direct" || !strings.HasPrefix(id, "avatar-17-") || streamErr != nil || loc != base+"/upload" {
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
