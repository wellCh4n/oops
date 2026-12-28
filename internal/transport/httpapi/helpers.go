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
	"github.com/wellch4n/oops/internal/bizerr"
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
	return bizerr.New(name + " is not available")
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
		return "", bizerr.New("Path is required")
	}
	trimmed := strings.TrimSpace(rawPath)
	if strings.HasSuffix(trimmed, "/") {
		safeName, err := sanitizeUploadFileName(originalFilename)
		if err != nil {
			return "", err
		}
		if safeName == "" {
			return "", bizerr.New("Upload filename is required")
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
		return "", bizerr.New("Invalid upload filename")
	}
	if strings.Contains(tail, "\x00") || strings.Contains(tail, "\n") {
		return "", bizerr.New("Invalid upload filename")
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
