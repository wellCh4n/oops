package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/wellch4n/oops/assets"
)

const skillPromptPlaceholder = `SERVER_PROMPT = ""`

type skillScript struct {
	source []byte
	hash   string
}

func loadSkillScript(prompt string) (*skillScript, error) {
	raw, err := assets.FS.ReadFile("skill/oops.py")
	if err != nil {
		return nil, err
	}
	source := raw
	if trimmed := strings.TrimSpace(prompt); trimmed != "" {
		script := strings.Replace(string(raw), skillPromptPlaceholder, "SERVER_PROMPT = "+toPythonStringLiteral(trimmed), 1)
		source = []byte(script)
	}
	sum := sha256.Sum256(source)
	return &skillScript{
		source: source,
		hash:   hex.EncodeToString(sum[:]),
	}, nil
}

func toPythonStringLiteral(value string) string {
	var b strings.Builder
	b.Grow(len(value) + 16)
	b.WriteByte('"')
	for i := 0; i < len(value); {
		r, size := utf8.DecodeRuneInString(value[i:])
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(fmt.Sprintf(`\u%04x`, r))
			} else {
				b.WriteRune(r)
			}
		}
		i += size
	}
	b.WriteByte('"')
	return b.String()
}

func (h *Handler) skillHash(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain;charset=UTF-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(h.skill.hash))
}

func (h *Handler) skillSource(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain;charset=UTF-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(h.skill.source)
}
