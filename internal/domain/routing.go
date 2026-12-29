package domain

import (
	"regexp"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
)

type Domain struct {
	ID           string
	CreatedTime  time.Time
	Host         string
	Description  string
	HTTPS        bool
	CertMode     *DomainCertMode
	CertPEM      *string
	KeyPEM       *string
	CertSubject  *string
	CertNotAfter *time.Time
	Environment  string
}

func (d *Domain) AllowsEnvironment(candidate string) bool {
	return d != nil && d.Environment != "" && d.Environment == candidate
}

var domainHostPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$`)

// NormalizeDomainHost strips leading "*." and trims whitespace.
func NormalizeDomainHost(host string) string {
	trimmed := strings.TrimSpace(host)
	return strings.TrimPrefix(trimmed, "*.")
}

// ValidateDomainHost enforces lowercase valid DNS host format.
func ValidateDomainHost(host string) error {
	if strings.TrimSpace(host) == "" {
		return apperr.New("Domain host is required")
	}
	if host != strings.ToLower(host) {
		return apperr.Newf("Domain must be lowercase: %s", host)
	}
	if !domainHostPattern.MatchString(host) {
		return apperr.Newf("Invalid domain format: %s", host)
	}
	return nil
}

// FindBestDomainMatch returns the candidate whose host has the longest suffix match against fullHost.
func FindBestDomainMatch(fullHost string, candidates []*Domain) *Domain {
	lower := strings.ToLower(strings.TrimSpace(fullHost))
	if lower == "" || len(candidates) == 0 {
		return nil
	}
	var best *Domain
	for _, candidate := range candidates {
		if candidate == nil || candidate.Host == "" {
			continue
		}
		if lower == candidate.Host || strings.HasSuffix(lower, "."+candidate.Host) {
			if best == nil || len(candidate.Host) > len(best.Host) {
				best = candidate
			}
		}
	}
	return best
}
