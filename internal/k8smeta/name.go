package k8smeta

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/wellch4n/oops/internal/apperr"
)

const MaxResourceNameLength = 24

var (
	validNamePattern       = regexp.MustCompile(`^[a-z]([-a-z0-9]*[a-z0-9])?$`)
	environmentNamePattern = regexp.MustCompile(`^[A-Za-z]([-A-Za-z0-9]*[A-Za-z0-9])?$`)
)

// CheckResourceName validates a Kubernetes-compatible OOPS application/namespace name.
func CheckResourceName(name string) error {
	if strings.TrimSpace(name) == "" {
		return apperr.New("Name cannot be empty")
	}
	if len(name) > MaxResourceNameLength {
		return apperr.Newf("Name cannot exceed %d characters", MaxResourceNameLength)
	}
	if !validNamePattern.MatchString(name) {
		return apperr.New("Name must contain only lowercase letters, digits, and hyphens, start with a lowercase letter, and end with a letter or digit")
	}
	return nil
}

// CheckEnvironmentName validates an OOPS environment name (letters, digits, hyphens, max 24 chars).
func CheckEnvironmentName(name string) error {
	if strings.TrimSpace(name) == "" {
		return apperr.New("Name cannot be empty")
	}
	if len(name) > MaxResourceNameLength {
		return apperr.Newf("Name cannot exceed %d characters", MaxResourceNameLength)
	}
	if !environmentNamePattern.MatchString(name) {
		return apperr.New("Name must contain only letters, digits, and hyphens, start with a letter, and end with a letter or digit")
	}
	return nil
}

// SanitizeDNSLabel creates a safe RFC 1123 label prefix for generated Kubernetes resource names.
func SanitizeDNSLabel(raw string, maxLen int) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	var b strings.Builder
	prevDash := false
	for _, r := range lower {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if maxLen > 0 && len(out) > maxLen {
		out = strings.TrimRight(out[:maxLen], "-")
	}
	if out == "" {
		return fmt.Sprintf("r-%d", maxLen)
	}
	return out
}
