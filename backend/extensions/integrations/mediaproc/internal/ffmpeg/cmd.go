package ffmpeg

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"time"

	mediaprocport "github.com/reina0721/dokidoki/backend/contracts/infra/mediaproc"
)

const (
	subprocessWaitDelay = 3 * time.Second
	MaxStderrBytes      = 64 << 10 // 64 KiB bounded tail buffer prevents noisy streams from exhausting memory
	maxStdoutBytes      = 4 << 20  // 4 MiB safety cap on ffprobe JSON stdout
)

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

// TailBuffer retains at most max trailing bytes written to it without unbounded allocation.
type TailBuffer struct {
	max int
	buf []byte
}

func NewTailBuffer(maxBytes int) *TailBuffer {
	return &TailBuffer{max: maxBytes}
}

func (b *TailBuffer) Write(p []byte) (int, error) {
	total := len(p)
	if b.max <= 0 || total == 0 {
		return total, nil
	}
	if total >= b.max {
		if cap(b.buf) < b.max {
			b.buf = make([]byte, b.max)
		} else {
			b.buf = b.buf[:b.max]
		}
		copy(b.buf, p[total-b.max:])
		return total, nil
	}
	if len(b.buf)+total <= b.max {
		b.buf = append(b.buf, p...)
		return total, nil
	}
	keep := b.max - total
	copy(b.buf, b.buf[len(b.buf)-keep:])
	b.buf = b.buf[:keep]
	b.buf = append(b.buf, p...)
	return total, nil
}

func (b *TailBuffer) Bytes() []byte {
	return b.buf
}

type headCapBuffer struct {
	max      int
	overflow bool
	buf      []byte
}

func (b *headCapBuffer) Write(p []byte) (int, error) {
	total := len(p)
	if b.max <= 0 {
		b.overflow = true
		return total, nil
	}
	rem := b.max - len(b.buf)
	if rem <= 0 {
		b.overflow = true
		return total, nil
	}
	if total > rem {
		b.buf = append(b.buf, p[:rem]...)
		b.overflow = true
		return total, nil
	}
	b.buf = append(b.buf, p...)
	return total, nil
}

// runCommand invokes bin with explicit argv (never a shell), bounds stdout/stderr buffers,
// and tears down its entire process group on context cancellation.
func runCommand(ctx context.Context, bin string, args []string) (cmdOutput, error) {
	if err := ctx.Err(); err != nil {
		return cmdOutput{}, err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	configureProcessGroup(cmd)
	cmd.WaitDelay = subprocessWaitDelay

	stdout := &headCapBuffer{max: maxStdoutBytes}
	stderr := NewTailBuffer(MaxStderrBytes)
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	err := cmd.Run()
	out := cmdOutput{stdout: stdout.buf, stderr: stderr.Bytes()}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return out, ctxErr
		}
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			return out, fmt.Errorf("%w: binary %q not found", mediaprocport.ErrUnavailable, bin)
		}
		return out, fmt.Errorf("command %s failed: %w: %s", bin, err, summarizeStderr(out.stderr))
	}
	if stdout.overflow {
		return out, fmt.Errorf("%w: command %s stdout exceeded %d bytes", mediaprocport.ErrInvalidMedia, bin, maxStdoutBytes)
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
