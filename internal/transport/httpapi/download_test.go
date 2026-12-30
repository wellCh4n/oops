package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

type headerTrackingRecorder struct {
	*httptest.ResponseRecorder
	writeHeaderCalls int
}

func newHeaderTrackingRecorder() *headerTrackingRecorder {
	return &headerTrackingRecorder{ResponseRecorder: httptest.NewRecorder()}
}

func (r *headerTrackingRecorder) WriteHeader(code int) {
	r.writeHeaderCalls++
	r.ResponseRecorder.WriteHeader(code)
}

func (r *headerTrackingRecorder) Write(p []byte) (int, error) {
	if !r.Flushed && r.writeHeaderCalls == 0 {
		r.writeHeaderCalls++
	}
	return r.ResponseRecorder.Write(p)
}

type stubEnvRepo struct {
	env *domain.Environment
}

func (r stubEnvRepo) FindAll(context.Context) ([]*domain.Environment, error) {
	if r.env == nil {
		return nil, nil
	}
	return []*domain.Environment{r.env}, nil
}
func (r stubEnvRepo) FindByName(_ context.Context, name string) (*domain.Environment, error) {
	if r.env != nil && r.env.Name == name {
		return r.env, nil
	}
	return nil, nil
}
func (r stubEnvRepo) FindByID(context.Context, string) (*domain.Environment, error) { return nil, nil }
func (r stubEnvRepo) Save(_ context.Context, env *domain.Environment) (*domain.Environment, error) {
	return env, nil
}
func (r stubEnvRepo) DeleteByID(context.Context, string) error { return nil }

type stubPodFSGateway struct {
	size   int64
	stream func(ctx context.Context, output io.Writer) error
}

func (g stubPodFSGateway) ListDirectory(context.Context, *domain.Environment, string, string, string, string) ([]domain.PodFileEntry, error) {
	return nil, nil
}
func (g stubPodFSGateway) GetFileSize(context.Context, *domain.Environment, string, string, string, string) (int64, error) {
	return g.size, nil
}
func (g stubPodFSGateway) StreamFile(ctx context.Context, _ *domain.Environment, _, _, _, _ string, output io.Writer) error {
	return g.stream(ctx, output)
}
func (g stubPodFSGateway) UploadFile(context.Context, *domain.Environment, string, string, string, string, io.Reader) error {
	return nil
}
func (g stubPodFSGateway) DeletePath(context.Context, *domain.Environment, string, string, string, string) error {
	return nil
}
func (g stubPodFSGateway) RenamePath(context.Context, *domain.Environment, string, string, string, string, string) error {
	return nil
}
func (g stubPodFSGateway) CreateDirectory(context.Context, *domain.Environment, string, string, string, string) error {
	return nil
}

type stubPodLogGateway struct {
	download func(ctx context.Context, output io.Writer) error
}

func (g stubPodLogGateway) Stream(context.Context, *domain.Environment, string, string, string, domain.EventStreamSink) (io.Closer, error) {
	return nil, nil
}
func (g stubPodLogGateway) Download(ctx context.Context, _ *domain.Environment, _, _ string, _, _ time.Time, output io.Writer) error {
	return g.download(ctx, output)
}
func (g stubPodLogGateway) Retention(context.Context, *domain.Environment, string, string) domain.PodLogRetention {
	return domain.PodLogRetention{}
}

func TestStreamDownloadWriterHoldLastByte(t *testing.T) {
	cases := []struct {
		name      string
		chunks    []string
		want      string
		preFinish string
		committed bool
	}{
		{name: "empty", chunks: nil, want: "", preFinish: "", committed: false},
		{name: "single byte", chunks: []string{"x"}, want: "x", preFinish: "", committed: false},
		{name: "two bytes in one chunk", chunks: []string{"ab"}, want: "ab", preFinish: "a", committed: true},
		{name: "single-byte chunks", chunks: []string{"a", "b", "c"}, want: "abc", preFinish: "ab", committed: true},
		{name: "multi-chunk", chunks: []string{"hello ", "", "world", "!"}, want: "hello world!", preFinish: "hello world", committed: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := newHeaderTrackingRecorder()
			headers := http.Header{
				"Content-Type":   {"application/octet-stream"},
				"Content-Length": {strconv.Itoa(len(tc.want))},
			}
			sw := newStreamDownloadWriter(rec, headers, true)
			for _, chunk := range tc.chunks {
				n, err := sw.Write([]byte(chunk))
				if err != nil {
					t.Fatalf("Write(%q): %v", chunk, err)
				}
				if n != len(chunk) {
					t.Fatalf("Write(%q) = %d, want %d", chunk, n, len(chunk))
				}
			}
			if sw.Committed() != tc.committed {
				t.Fatalf("Committed() before Finish = %v, want %v", sw.Committed(), tc.committed)
			}
			if got := rec.Body.String(); got != tc.preFinish {
				t.Fatalf("body before Finish = %q, want %q", got, tc.preFinish)
			}
			if err := sw.Finish(); err != nil {
				t.Fatalf("Finish(): %v", err)
			}
			if rec.writeHeaderCalls != 1 {
				t.Fatalf("WriteHeader calls = %d, want 1", rec.writeHeaderCalls)
			}
			if got := rec.Body.String(); got != tc.want {
				t.Fatalf("final body = %q, want %q", got, tc.want)
			}
			if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(tc.want)) {
				t.Fatalf("Content-Length = %q, want %d", got, len(tc.want))
			}
		})
	}
}

func TestWriteFileDownloadHoldsFinalByteUntilStreamCompletes(t *testing.T) {
	payload := bytes.Repeat([]byte("0123456789abcdef"), 1024) // 16 KiB (> 4 KiB ResponseWriter buffer)
	env := &domain.Environment{Name: "prod"}
	ctxErrCh := make(chan error, 1)

	podFiles := service.NewPodFileSystemService(
		stubEnvRepo{env: env},
		stubPodFSGateway{
			size: int64(len(payload)),
			stream: func(ctx context.Context, output io.Writer) error {
				if _, err := output.Write(payload); err != nil {
					return err
				}
				// Simulate kubelet exec exit-status handshake RTT after stdout bytes finish.
				time.Sleep(40 * time.Millisecond)
				ctxErrCh <- ctx.Err()
				return nil
			},
		},
		config.PodFilesystemConfig{MaxDownloadSizeBytes: 1 << 20},
	)
	h := &Handler{deps: Deps{PodFiles: podFiles}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.writeFileDownload(w, r, env, "default", "app-0", "app", "/tmp/report.bin")
	}))
	defer srv.Close()

	// DisableKeepAlives mirrors nginx's `Connection: close` upstream header: the client
	// closes the TCP connection as soon as Content-Length bytes arrive.
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	got, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if resp.Header.Get("Content-Length") != strconv.Itoa(len(payload)) {
		t.Fatalf("Content-Length = %q, want %d", resp.Header.Get("Content-Length"), len(payload))
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("downloaded %d bytes, want %d", len(got), len(payload))
	}
	if ctxErr := <-ctxErrCh; ctxErr != nil {
		t.Fatalf("request context cancelled before StreamFile finished: %v", ctxErr)
	}
}

func TestWriteFileDownloadErrorHandling(t *testing.T) {
	env := &domain.Environment{Name: "prod"}

	t.Run("pre-stream error returns clean JSON without download headers", func(t *testing.T) {
		podFiles := service.NewPodFileSystemService(
			stubEnvRepo{env: env},
			stubPodFSGateway{
				size: 1024,
				stream: func(context.Context, io.Writer) error {
					return apperr.New("File not found")
				},
			},
			config.PodFilesystemConfig{MaxDownloadSizeBytes: 1 << 20},
		)
		h := &Handler{deps: Deps{PodFiles: podFiles}}
		rec := newHeaderTrackingRecorder()
		req := httptest.NewRequest(http.MethodGet, "/download", nil)
		h.writeFileDownload(rec, req, env, "default", "app-0", "app", "/tmp/missing.txt")

		if rec.writeHeaderCalls != 1 {
			t.Fatalf("WriteHeader calls = %d, want 1", rec.writeHeaderCalls)
		}
		if got := rec.Header().Get("Content-Disposition"); got != "" {
			t.Fatalf("expected no Content-Disposition on JSON error, got %q", got)
		}
		if got := rec.Header().Get("Content-Length"); got != "" {
			t.Fatalf("expected no file Content-Length on JSON error, got %q", got)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("Content-Type = %q, want application/json", ct)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal error envelope: %v body=%q", err, rec.Body.String())
		}
		if payload["success"] != false || payload["message"] != "File not found" {
			t.Fatalf("unexpected envelope: %#v", payload)
		}
	})

	t.Run("mid-stream error does not double-write headers or append JSON", func(t *testing.T) {
		podFiles := service.NewPodFileSystemService(
			stubEnvRepo{env: env},
			stubPodFSGateway{
				size: 1024,
				stream: func(_ context.Context, output io.Writer) error {
					_, _ = output.Write([]byte("partial-data"))
					return errors.New("stream reset")
				},
			},
			config.PodFilesystemConfig{MaxDownloadSizeBytes: 1 << 20},
		)
		h := &Handler{deps: Deps{PodFiles: podFiles}}
		rec := newHeaderTrackingRecorder()
		req := httptest.NewRequest(http.MethodGet, "/download", nil)
		h.writeFileDownload(rec, req, env, "default", "app-0", "app", "/tmp/data.bin")

		if rec.writeHeaderCalls != 1 {
			t.Fatalf("WriteHeader calls = %d, want 1", rec.writeHeaderCalls)
		}
		if strings.Contains(rec.Body.String(), `"success"`) {
			t.Fatalf("JSON error leaked into committed binary stream: %q", rec.Body.String())
		}
		if got := rec.Body.String(); got != "partial-dat" {
			t.Fatalf("body = %q, want %q", got, "partial-dat")
		}
	})
}

func TestDownloadPodLogErrorHandling(t *testing.T) {
	env := &domain.Environment{Name: "prod"}

	newHandler := func(download func(ctx context.Context, output io.Writer) error) *Handler {
		apps := service.NewApplicationService(
			nil,
			stubEnvRepo{env: env},
			nil,
			nil,
			nil,
			nil,
			nil,
			nil,
			stubPodLogGateway{download: download},
		)
		return &Handler{deps: Deps{Applications: apps}}
	}

	t.Run("pre-stream error returns clean JSON without Content-Disposition", func(t *testing.T) {
		h := newHandler(func(context.Context, io.Writer) error {
			return apperr.New("Pod not found")
		})
		rec := newHeaderTrackingRecorder()
		req := httptest.NewRequest(http.MethodGet, "/log/download?environment=prod", nil)
		h.downloadPodLog(rec, req)

		if rec.writeHeaderCalls != 1 {
			t.Fatalf("WriteHeader calls = %d, want 1", rec.writeHeaderCalls)
		}
		if got := rec.Header().Get("Content-Disposition"); got != "" {
			t.Fatalf("expected no Content-Disposition on error, got %q", got)
		}
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("unmarshal error envelope: %v", err)
		}
		if payload["success"] != false || payload["message"] != "Pod not found" {
			t.Fatalf("unexpected envelope: %#v", payload)
		}
	})

	t.Run("empty log returns 200 with download headers", func(t *testing.T) {
		h := newHandler(func(context.Context, io.Writer) error { return nil })
		rec := newHeaderTrackingRecorder()
		req := httptest.NewRequest(http.MethodGet, "/log/download?environment=prod", nil)
		h.downloadPodLog(rec, req)

		if rec.writeHeaderCalls != 1 || rec.Code != http.StatusOK {
			t.Fatalf("calls=%d code=%d, want 1/200", rec.writeHeaderCalls, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/plain;charset=UTF-8" {
			t.Fatalf("Content-Type = %q", ct)
		}
		if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment;") {
			t.Fatalf("Content-Disposition = %q", cd)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("expected empty body, got %q", rec.Body.String())
		}
	})

	t.Run("mid-stream error does not double-write headers or append JSON", func(t *testing.T) {
		h := newHandler(func(_ context.Context, output io.Writer) error {
			_, _ = io.WriteString(output, "line 1\n")
			return errors.New("connection lost")
		})
		rec := newHeaderTrackingRecorder()
		req := httptest.NewRequest(http.MethodGet, "/log/download?environment=prod", nil)
		h.downloadPodLog(rec, req)

		if rec.writeHeaderCalls != 1 {
			t.Fatalf("WriteHeader calls = %d, want 1", rec.writeHeaderCalls)
		}
		if got := rec.Body.String(); got != "line 1\n" {
			t.Fatalf("body = %q, want %q", got, "line 1\n")
		}
	})
}
