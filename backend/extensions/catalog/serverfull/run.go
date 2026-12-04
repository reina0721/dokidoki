package serverfull

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"time"

	"github.com/reina0721/dokidoki/backend/extensions/assemble"
	"github.com/reina0721/dokidoki/backend/kernel/host"
)

// Run starts the full profile, waits for cancellation or a host fault, then drains it.
func Run(ctx context.Context) error {
	return RunWithDiagnostics(ctx, nil)
}

// RunWithDiagnostics also reports one terminal failure to the command's
// writer, even if configuration prevented the instance logger from starting.
func RunWithDiagnostics(ctx context.Context, diagnostics io.Writer) (err error) {
	phase := "assemble"
	defer func() {
		if err != nil && diagnostics != nil {
			reportFailure(diagnostics, phase, err)
		}
	}()
	plan, err := assemble.Build(ctx, Catalog(), nil)
	if err != nil {
		return err
	}
	phase = "host"
	application, err := host.New(plan, host.Options{})
	if err != nil {
		return err
	}
	phase = "start"
	startup, finishStartup := context.WithTimeout(ctx, startupTimeout(plan))
	err = application.Start(startup)
	finishStartup()
	if err != nil {
		return err
	}
	cause := application.Wait(ctx)
	phase = "stop"
	if cause != nil {
		phase = "run"
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 25*time.Second)
	defer cancel()
	return errors.Join(cause, application.Stop(shutdown))
}

func reportFailure(w io.Writer, phase string, err error) {
	attrs := []slog.Attr{slog.String("profile", "serverfull"), slog.String("phase", phase)}
	if ids := assemble.MissingSelectedUnits(err); len(ids) > 0 {
		attrs = append(attrs, slog.Any("missing_units", ids))
	}
	if owner, field, ok := assemble.ConfigurationLocation(err); ok {
		// These deployment keys predate the pluggable audit destination.
		if owner == "system.auditstore.adapter.mongo.destination" {
			switch field {
			case "AUDIT_DATABASE", "AUDIT_READER_USER", "AUDIT_READER_ROLE", "AUDIT_RETENTION_DAYS", "AUDIT_JOURNAL_PATH", "AUDIT_JOURNAL_CAPACITY":
				owner = "system.auditstore.sink"
			}
		}
		owner = deployedConfigOwner(owner, field)
		attrs = append(attrs, slog.String("owner", owner))
		if field != "" {
			attrs = append(attrs, slog.String("field", field))
		}
	}
	logger := slog.New(slog.NewJSONHandler(w, nil))
	logger.LogAttrs(context.Background(), slog.LevelError, "server stopped", attrs...)
}

// The full site reserves fifteen seconds for setup outside the owners' budgets.
func startupTimeout(plan host.Plan) time.Duration {
	total := 15 * time.Second
	for _, unit := range plan.Units {
		if unit.InitBudget > math.MaxInt64-total {
			return math.MaxInt64
		}
		total += max(0, unit.InitBudget)
	}
	return total
}

// Operators running a deployment with the original keys retain their diagnostic owner.
func deployedConfigOwner(owner, field string) string {
	switch owner {
	case "integrations.image-upload.sign":
		switch field {
		case "CF_IMAGES_ENDPOINT_URL", "CF_IMAGES_TOKEN", "DEPENDENCY_CFIMAGES_POLICY", "IMAGE_SIGNING_DEPENDENCY_POLICY":
			return "integrations.cfimages.sign"
		}
	case "integrations.video-upload.reserve":
		switch field {
		case "CF_STREAM_TOKEN", "CF_STREAM_TUS_ENDPOINT_URL", "DEPENDENCY_CFSTREAM_POLICY", "VIDEO_UPLOAD_DEPENDENCY_POLICY":
			return "integrations.cfstream.create"
		}
	case "integrations.video-search.index":
		switch field {
		case "DEPENDENCY_ELASTICVIDEO_POLICY", "ELASTICSEARCH_ADMIN_PASSWORD", "ELASTICSEARCH_ADMIN_USERNAME", "ELASTICSEARCH_CLUSTER_HOST", "ELASTICSEARCH_READ_PASSWORD", "ELASTICSEARCH_READ_USERNAME", "ELASTICSEARCH_VIDEO_INDEX", "ELASTICSEARCH_WRITE_PASSWORD", "ELASTICSEARCH_WRITE_USERNAME", "VIDEO_INDEX_DEPENDENCY_POLICY":
			return "integrations.elasticvideo.index"
		}
	case "integrations.secret-reader.read":
		switch field {
		case "AWS_SECRET_ACCESS_KEY", "AWS_SECRET_ACCESS_SECRET", "AWS_SECRET_NAME", "AWS_SECRET_REGION", "AWS_STAGING_BACKEND_SECRET_ID", "DEPENDENCY_AWSSECRETS_POLICY", "SECRET_READ_DEPENDENCY_POLICY", "SERVER_ENV":
			return "integrations.awssecrets.read"
		}
	case "integrations.mail-delivery.send":
		switch field {
		case "*_EMAIL_SENDER_ADDRESS", "DEPENDENCY_SMTP_POLICY", "DOKIDOKI_EMAIL_SENDER_ADDRESS", "EMAIL_DELIVERY_DEPENDENCY_POLICY", "SMTP_ENDPOINT", "SMTP_PASSWORD", "SMTP_PORT", "SMTP_USER_NAME":
			return "integrations.smtp.delivery"
		}
	}
	return owner
}
