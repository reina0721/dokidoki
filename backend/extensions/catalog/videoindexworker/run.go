package videoindexworker

import (
	"context"
	"io"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
)

func Run(ctx context.Context, diagnostics io.Writer) error {
	return assemble.SuperviseWithConfigOwner(ctx, Catalog(), diagnostics, func(owner, field string) string {
		switch owner {
		case "integrations.video-search.index":
			switch field {
			case "DEPENDENCY_ELASTICVIDEO_POLICY", "ELASTICSEARCH_ADMIN_PASSWORD", "ELASTICSEARCH_ADMIN_USERNAME", "ELASTICSEARCH_CLUSTER_HOST", "ELASTICSEARCH_READ_PASSWORD", "ELASTICSEARCH_READ_USERNAME", "ELASTICSEARCH_VIDEO_INDEX", "ELASTICSEARCH_WRITE_PASSWORD", "ELASTICSEARCH_WRITE_USERNAME", "VIDEO_INDEX_DEPENDENCY_POLICY":
				return "integrations.elasticvideo.index"
			}
		}
		return owner
	})
}
