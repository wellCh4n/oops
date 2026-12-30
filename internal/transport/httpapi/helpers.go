package httpapi

import (
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/wellch4n/oops/internal/apperr"
)

func urlParam(r *http.Request, key string) string {
	return chi.URLParam(r, key)
}

func queryString(r *http.Request, key string) string {
	return r.URL.Query().Get(key)
}

func queryInt(r *http.Request, key string, fallback int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return value
}

func queryBool(r *http.Request, key string, fallback bool) bool {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return value
}

func queryOptionalInt(r *http.Request, key string) *int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return nil
	}
	return &value
}

func missingService(name string) error {
	return apperr.New(name + " is not available")
}

func contentDisposition(fileName string) string {
	escaped := url.PathEscape(fileName)
	return "attachment; filename=\"" + fileName + "\"; filename*=UTF-8''" + escaped
}

func fileNameFromPath(filePath string) string {
	trimmed := strings.TrimRight(filePath, "/")
	if trimmed == "" {
		return "download"
	}
	return path.Base(trimmed)
}

func resolveUploadTargetPath(rawPath, originalFilename string) (string, error) {
	if strings.TrimSpace(rawPath) == "" {
		return "", apperr.New("Path is required")
	}
	trimmed := strings.TrimSpace(rawPath)
	if strings.HasSuffix(trimmed, "/") {
		safeName, err := sanitizeUploadFileName(originalFilename)
		if err != nil {
			return "", err
		}
		if safeName == "" {
			return "", apperr.New("Upload filename is required")
		}
		return trimmed + safeName, nil
	}
	return trimmed, nil
}

func sanitizeUploadFileName(originalFilename string) (string, error) {
	trimmed := strings.TrimSpace(originalFilename)
	if trimmed == "" {
		return "", nil
	}
	slashIndex := strings.LastIndex(trimmed, "/")
	backslashIndex := strings.LastIndex(trimmed, "\\")
	if backslashIndex > slashIndex {
		slashIndex = backslashIndex
	}
	tail := trimmed
	if slashIndex >= 0 {
		tail = trimmed[slashIndex+1:]
	}
	if tail == "" || tail == "." || tail == ".." {
		return "", apperr.New("Invalid upload filename")
	}
	if strings.Contains(tail, "\x00") || strings.Contains(tail, "\n") {
		return "", apperr.New("Invalid upload filename")
	}
	return tail, nil
}

func stampForFileName(instant *time.Time) string {
	if instant == nil {
		return "any"
	}
	return instant.UTC().Format("20060102-1504") + "Z"
}

func copyStream(dst io.Writer, src io.Reader) error {
	_, err := io.Copy(dst, src)
	return err
}

// streamDownloadWriter delays committing download headers until bytes are
// actually written so pre-stream failures can still return a normal JSON error
// envelope. When holdLastByte is true, it retains the final byte until Finish
// is called so a reverse proxy with Connection: close (such as nginx) does not
// see Content-Length satisfied and close the upstream connection while the
// upstream Kubernetes exec session is still completing its exit handshake.
type streamDownloadWriter struct {
	w            http.ResponseWriter
	headers      http.Header
	holdLastByte bool
	committed    bool
	hasHeld      bool
	held         [1]byte
}

func newStreamDownloadWriter(w http.ResponseWriter, headers http.Header, holdLastByte bool) *streamDownloadWriter {
	return &streamDownloadWriter{
		w:            w,
		headers:      headers,
		holdLastByte: holdLastByte,
	}
}

func (s *streamDownloadWriter) commit() {
	if s.committed {
		return
	}
	s.committed = true
	for k, vals := range s.headers {
		s.w.Header().Del(k)
		for _, v := range vals {
			s.w.Header().Add(k, v)
		}
	}
	s.w.WriteHeader(http.StatusOK)
}

func (s *streamDownloadWriter) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if !s.holdLastByte {
		s.commit()
		return s.w.Write(p)
	}
	if !s.hasHeld {
		if len(p) == 1 {
			s.held[0] = p[0]
			s.hasHeld = true
			return 1, nil
		}
		s.commit()
		n, err := s.w.Write(p[:len(p)-1])
		if err != nil {
			return n, err
		}
		s.held[0] = p[len(p)-1]
		s.hasHeld = true
		return len(p), nil
	}
	s.commit()
	if _, err := s.w.Write(s.held[:]); err != nil {
		return 0, err
	}
	s.hasHeld = false
	if len(p) > 1 {
		n, err := s.w.Write(p[:len(p)-1])
		if err != nil {
			return n, err
		}
	}
	s.held[0] = p[len(p)-1]
	s.hasHeld = true
	return len(p), nil
}

func (s *streamDownloadWriter) Finish() error {
	s.commit()
	if s.hasHeld {
		s.hasHeld = false
		_, err := s.w.Write(s.held[:])
		return err
	}
	return nil
}

func (s *streamDownloadWriter) Committed() bool {
	return s.committed
}
