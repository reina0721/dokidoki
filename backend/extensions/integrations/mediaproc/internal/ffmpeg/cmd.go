package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const subprocessWaitDelay = 3 * time.Second

// Engine executes media probing, transcoding, cover extraction, and sprite generation via ffmpeg/ffprobe.
type Engine struct {
	ffmpegBin  string
	ffprobeBin string
	threads    int
}

// New constructs an Engine without performing any I/O during registration.
func New(ffmpegBin, ffprobeBin string, threads int) *Engine {
	if strings.TrimSpace(ffmpegBin) == "" {
		ffmpegBin = "ffmpeg"
	}
	if strings.TrimSpace(ffprobeBin) == "" {
		ffprobeBin = "ffprobe"
	}
	if threads < 0 {
		threads = 0
	}
	return &Engine{
		ffmpegBin:  ffmpegBin,
		ffprobeBin: ffprobeBin,
		threads:    threads,
	}
}

type cmdOutput struct {
	stdout []byte
	stderr []byte
}

// runCommand invokes bin with explicit argv (never a shell) and tears down its
// entire process group on context cancellation.
func runCommand(ctx context.Context, bin string, args []string) (cmdOutput, error) {
	if err := ctx.Err(); err != nil {
		return cmdOutput{}, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	configureProcessGroup(cmd)
	cmd.WaitDelay = subprocessWaitDelay

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	out := cmdOutput{stdout: stdout.Bytes(), stderr: stderr.Bytes()}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return out, ctxErr
		}
		if errors.Is(err, exec.ErrNotFound) {
			return out, fmt.Errorf("%w: binary %q not found", mediaprocport.ErrUnavailable, bin)
		}
		return out, fmt.Errorf("command %s failed: %w: %s", bin, err, summarizeStderr(out.stderr))
	}
	return out, nil
}

func summarizeStderr(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "no stderr output"
	}
	lines := strings.Split(text, "\n")
	if len(lines) > 6 {
		lines = lines[len(lines)-6:]
	}
	joined := strings.Join(lines, " | ")
	if len(joined) > 400 {
		joined = joined[len(joined)-400:]
	}
	return joined
}
