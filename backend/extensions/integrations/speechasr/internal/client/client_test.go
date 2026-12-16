package client_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/reina0721/dokidoki/backend/contracts/infra/asr"
	"github.com/reina0721/dokidoki/backend/extensions/integrations/speechasr/internal/client"
)

type spyGate struct {
	begins   int
	failures int
	blockErr error
}

func (g *spyGate) Begin(ctx context.Context) (context.Context, func(bool), error) {
	g.begins++
	if g.blockErr != nil {
		return nil, nil, g.blockErr
	}
	return ctx, func(failed bool) {
		if failed {
			g.failures++
		}
	}, nil
}

func TestDisabledDriverReturnsUnavailable(t *testing.T) {
	c := client.New(client.Settings{Driver: client.DriverDisabled}, nil, nil)
	_, err := c.Transcribe(t.Context(), asr.Request{AudioPath: "/tmp/sample.wav"})
	if !errors.Is(err, asr.ErrUnavailable) {
		t.Fatalf("got err %v, want asr.ErrUnavailable", err)
	}
}

func TestSandboxDriverReturnsDeterministicWebVTT(t *testing.T) {
	c := client.New(client.Settings{Driver: client.DriverSandbox}, nil, nil)
	res, err := c.Transcribe(t.Context(), asr.Request{
		AudioPath:    "/tmp/ignored.wav",
		LanguageHint: "ja",
	})
	if err != nil {
		t.Fatalf("sandbox Transcribe failed: %v", err)
	}
	if res.Language != "ja" {
		t.Fatalf("Language = %q, want ja", res.Language)
	}
	if !strings.HasPrefix(res.WebVTT, "WEBVTT\n\n") || len(res.Cues) != 2 {
		t.Fatalf("unexpected sandbox result: %+v", res)
	}
	if res.Cues[0].Start != 0 || res.Cues[0].End != 2500*time.Millisecond {
		t.Fatalf("unexpected cue[0] timing: %+v", res.Cues[0])
	}
}

func TestHTTPDriverMultipartAuthGateAndSameOrigin(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "clip.wav")
	audioPayload := []byte("RIFF-fake-audio-bytes")
	if err := os.WriteFile(audioPath, audioPayload, 0o600); err != nil {
		t.Fatal(err)
	}

	var gotAuth, gotModel, gotRespFmt, gotLang, gotFilename string
	var gotFileBytes []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/audio/transcriptions":
			gotAuth = r.Header.Get("Authorization")
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("ParseMultipartForm: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			gotModel = r.FormValue("model")
			gotRespFmt = r.FormValue("response_format")
			gotLang = r.FormValue("language")

			f, hdr, err := r.FormFile("file")
			if err != nil {
				t.Errorf("FormFile: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			gotFilename = hdr.Filename
			gotFileBytes, _ = io.ReadAll(f)
			_ = f.Close() // Multipart test upload descriptor closed after reading payload.

			w.Header().Set("Content-Type", "text/vtt")
			_, _ = io.WriteString(w, "WEBVTT\n\nNOTE auto-generated\n\n1\n00:00:00.250 --> 00:00:01.750 align:start\nHello world\nSecond line\n\n00:02.000 --> 00:04.500\nNext cue\n")

		case "/v1/audio/fail":
			w.WriteHeader(http.StatusServiceUnavailable)

		case "/v1/audio/redirect":
			http.Redirect(w, r, "https://other-origin.invalid/leak", http.StatusFound)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	t.Run("successful transcription", func(t *testing.T) {
		gate := &spyGate{}
		c := client.New(client.Settings{
			Driver:       client.DriverHTTP,
			HTTPEndpoint: srv.URL + "/v1/audio/transcriptions",
			HTTPAPIKey:   "secret-token",
			Model:        "whisper-1",
		}, srv.Client(), gate)

		res, err := c.Transcribe(t.Context(), asr.Request{
			AudioPath:    audioPath,
			LanguageHint: "en",
		})
		if err != nil {
			t.Fatalf("HTTP Transcribe failed: %v", err)
		}
		if gotAuth != "Bearer secret-token" {
			t.Fatalf("Authorization = %q, want Bearer secret-token", gotAuth)
		}
		if gotModel != "whisper-1" || gotRespFmt != "vtt" || gotLang != "en" || gotFilename != "clip.wav" {
			t.Fatalf("unexpected multipart fields: model=%q fmt=%q lang=%q file=%q", gotModel, gotRespFmt, gotLang, gotFilename)
		}
		if string(gotFileBytes) != string(audioPayload) {
			t.Fatalf("uploaded file bytes mismatch: got %q", string(gotFileBytes))
		}
		if gate.begins != 1 || gate.failures != 0 {
			t.Fatalf("unexpected gate counts: %+v", gate)
		}
		if len(res.Cues) != 2 {
			t.Fatalf("got %d cues, want 2: %+v", len(res.Cues), res.Cues)
		}
		if res.Cues[0].Start != 250*time.Millisecond || res.Cues[0].End != 1750*time.Millisecond || res.Cues[0].Text != "Hello world\nSecond line" {
			t.Fatalf("unexpected cue[0]: %+v", res.Cues[0])
		}
		if res.Cues[1].Start != 2*time.Second || res.Cues[1].End != 4500*time.Millisecond || res.Cues[1].Text != "Next cue" {
			t.Fatalf("unexpected cue[1]: %+v", res.Cues[1])
		}
	})

	t.Run("upstream 503 maps to ErrUnavailable and reports gate failure", func(t *testing.T) {
		gate := &spyGate{}
		c := client.New(client.Settings{
			Driver:       client.DriverHTTP,
			HTTPEndpoint: srv.URL + "/v1/audio/fail",
			HTTPAPIKey:   "secret-token",
		}, srv.Client(), gate)

		_, err := c.Transcribe(t.Context(), asr.Request{AudioPath: audioPath})
		if !errors.Is(err, asr.ErrUnavailable) {
			t.Fatalf("got err %v, want asr.ErrUnavailable", err)
		}
		if gate.begins != 1 || gate.failures != 1 {
			t.Fatalf("expected 1 gate failure, got %+v", gate)
		}
	})

	t.Run("cross-origin redirect is blocked by SameOriginClient", func(t *testing.T) {
		c := client.New(client.Settings{
			Driver:       client.DriverHTTP,
			HTTPEndpoint: srv.URL + "/v1/audio/redirect",
			HTTPAPIKey:   "secret-token",
		}, srv.Client(), nil)

		_, err := c.Transcribe(t.Context(), asr.Request{AudioPath: audioPath})
		if !errors.Is(err, asr.ErrUnavailable) {
			t.Fatalf("expected ErrUnavailable on cross-origin redirect, got %v", err)
		}
	})
}

const cliFixtureEnv = "DOKIDOKI_TEST_ASR_CLIENT"

func TestMain(m *testing.M) {
	if os.Getenv(cliFixtureEnv) == "1" {
		os.Exit(runCLI(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func runCLI(args []string) int {
	if len(args) < 5 || args[3] != "--output_dir" || !strings.HasPrefix(filepath.Base(args[4]), "dokidoki-asr-") {
		return 2
	}
	record, err := json.Marshal(args)
	if err != nil || os.WriteFile(filepath.Join(filepath.Dir(args[0]), "args.json"), record, 0600) != nil {
		return 3
	}
	out := strings.TrimSuffix(filepath.Base(args[0]), filepath.Ext(args[0])) + ".vtt"
	const vtt = `WEBVTT

00:00:00.000 --> 00:00:01.200
CLI fixture cue one

00:00:01.200 --> 00:00:03.400
CLI fixture cue two
`
	if err := os.WriteFile(filepath.Join(args[4], out), []byte(vtt), 0600); err != nil {
		return 4
	}
	return 0
}

func TestCLIDriverInvokesExplicitArgvAndReadsGeneratedVTT(t *testing.T) {
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "speech & voice.wav")
	if err := os.WriteFile(audioPath, []byte("fake-audio"), 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	modelPath := filepath.Join(tmp, "small model.pt")
	argsRecord := filepath.Join(tmp, "args.json")
	t.Setenv(cliFixtureEnv, "1")
	c := client.New(client.Settings{
		Driver:       client.DriverCLI,
		CLIBin:       exe,
		CLIModelPath: modelPath,
	}, nil, nil)

	res, err := c.Transcribe(t.Context(), asr.Request{
		AudioPath:    audioPath,
		LanguageHint: "zh",
	})
	if err != nil {
		t.Fatalf("CLI Transcribe failed: %v", err)
	}
	if res.Language != "zh" || len(res.Cues) != 2 {
		t.Fatalf("unexpected CLI result: %+v", res)
	}
	if res.Cues[0].Text != "CLI fixture cue one" || res.Cues[1].End != 3400*time.Millisecond {
		t.Fatalf("unexpected CLI cues: %+v", res.Cues)
	}

	recorded, err := os.ReadFile(argsRecord)
	if err != nil {
		t.Fatalf("read recorded argv: %v", err)
	}
	var args []string
	if err := json.Unmarshal(recorded, &args); err != nil {
		t.Fatal(err)
	}
	if len(args) != 9 {
		t.Fatalf("unexpected CLI argv: %q", args)
	}
	outDir := args[4]
	want := []string{audioPath, "--output_format", "vtt", "--output_dir", outDir, "--model", modelPath, "--language", "zh"}
	if !slices.Equal(args, want) {
		t.Fatalf("CLI argv %q, want %q", args, want)
	}
	if _, err := os.Stat(outDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary CLI output still present: %v", err)
	}

	t.Run("missing binary returns ErrUnavailable", func(t *testing.T) {
		missing := client.New(client.Settings{
			Driver: client.DriverCLI,
			CLIBin: filepath.Join(tmp, "does-not-exist"),
		}, nil, nil)
		_, err := missing.Transcribe(t.Context(), asr.Request{AudioPath: audioPath})
		if !errors.Is(err, asr.ErrUnavailable) {
			t.Fatalf("got err %v, want asr.ErrUnavailable", err)
		}
	})
}

func TestHTTPDriverStreamsMultiMegabyteMultipartWithPipeAndCleanAbort(t *testing.T) {
	const fileSize = 8 << 20 // 8 MiB payload exceeds socket buffers to exercise true io.Pipe streaming & early-close unblock.
	tmp := t.TempDir()
	audioPath := filepath.Join(tmp, "large_stream.m4a")

	f, err := os.OpenFile(audioPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	wantHasher := sha256.New()
	chunk := make([]byte, 64<<10)
	for i := range chunk {
		chunk[i] = byte((i*31 + 7) & 0xff)
	}
	for written := 0; written < fileSize; written += len(chunk) {
		_, _ = f.Write(chunk)
		_, _ = wantHasher.Write(chunk)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	wantSum := wantHasher.Sum(nil)

	var sawStreamingContentLength int64
	var gotFileBytes int64
	var gotSum []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/stream":
			sawStreamingContentLength = r.ContentLength
			_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			mr := multipart.NewReader(r.Body, params["boundary"])
			h := sha256.New()
			for {
				part, pErr := mr.NextPart()
				if errors.Is(pErr, io.EOF) {
					break
				}
				if pErr != nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if part.FormName() == "file" {
					n, copyErr := io.Copy(h, part)
					_ = part.Close()
					if copyErr != nil {
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					gotFileBytes = n
				} else {
					_, _ = io.Copy(io.Discard, part)
					_ = part.Close()
				}
			}
			gotSum = h.Sum(nil)
			w.Header().Set("Content-Type", "text/vtt")
			_, _ = io.WriteString(w, "WEBVTT\n\n00:00:00.000 --> 00:00:01.000\nStreamed OK\n")

		case "/v1/early-abort":
			// Reject immediately without draining the 8 MiB pipe stream to verify zero deadlock/leak.
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer srv.Close()

	c := client.New(client.Settings{
		Driver:       client.DriverHTTP,
		HTTPEndpoint: srv.URL + "/v1/stream",
		Model:        "whisper-1",
	}, srv.Client(), nil)

	res, err := c.Transcribe(t.Context(), asr.Request{AudioPath: audioPath, LanguageHint: "en"})
	if err != nil {
		t.Fatalf("streaming Transcribe failed: %v", err)
	}
	if sawStreamingContentLength != -1 {
		t.Fatalf("expected chunked/unbuffered io.Pipe request (ContentLength=-1), got %d", sawStreamingContentLength)
	}
	if gotFileBytes != fileSize || !slices.Equal(gotSum, wantSum) {
		t.Fatalf("streamed file mismatch: bytes=%d (want %d) shaMatch=%v", gotFileBytes, fileSize, slices.Equal(gotSum, wantSum))
	}
	if len(res.Cues) != 1 || res.Cues[0].Text != "Streamed OK" {
		t.Fatalf("unexpected cues: %+v", res.Cues)
	}

	// Early 503 while 8 MiB pipe producer is blocked in pw.Write must unblock cleanly and release audioFile!
	abortClient := client.New(client.Settings{
		Driver:       client.DriverHTTP,
		HTTPEndpoint: srv.URL + "/v1/early-abort",
	}, srv.Client(), nil)
	if _, err := abortClient.Transcribe(t.Context(), asr.Request{AudioPath: audioPath}); !errors.Is(err, asr.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on early abort, got %v", err)
	}
	// Verify file descriptor was closed synchronously before Transcribe returned.
	if err := os.Remove(audioPath); err != nil {
		t.Fatalf("expected audio file descriptor closed after early abort, remove err: %v", err)
	}
}
