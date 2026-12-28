package crypto

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var legacyPrivateKeyPattern = regexp.MustCompile(`-----BEGIN (RSA|EC) PRIVATE KEY-----`)

// CertMeta holds parsed metadata from an X.509 PEM certificate.
type CertMeta struct {
	Subject  string
	NotAfter time.Time
	DNSNames []string
}

// ParseCertificate parses a PEM-encoded X.509 certificate and returns its metadata.
func ParseCertificate(certPEM string) (*CertMeta, error) {
	if strings.TrimSpace(certPEM) == "" {
		return nil, errors.New("Certificate content is empty")
	}
	block, _ := pem.Decode([]byte(certPEM))
	for block != nil && block.Type != "CERTIFICATE" {
		block, _ = pem.Decode(block.Bytes)
	}
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, errors.New("Invalid certificate format, expected PEM (-----BEGIN CERTIFICATE-----)")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("Failed to parse certificate: %w", err)
	}
	return &CertMeta{
		Subject:  cert.Subject.String(),
		NotAfter: cert.NotAfter,
		DNSNames: extractDNSNames(cert),
	}, nil
}

func extractDNSNames(cert *x509.Certificate) []string {
	seen := make(map[string]struct{})
	var names []string
	add := func(name string) {
		lower := strings.ToLower(strings.TrimSpace(name))
		if lower == "" {
			return
		}
		if _, exists := seen[lower]; exists {
			return
		}
		seen[lower] = struct{}{}
		names = append(names, lower)
	}
	if cert.Subject.CommonName != "" {
		add(cert.Subject.CommonName)
	}
	for _, dnsName := range cert.DNSNames {
		add(dnsName)
	}
	return names
}

// HostMatchesCert checks whether a domain host matches any DNS name extracted from a certificate.
func HostMatchesCert(host string, certDNSNames []string) bool {
	if host == "" || len(certDNSNames) == 0 {
		return false
	}
	normalizedHost := stripWildcard(host)
	for _, certName := range certDNSNames {
		if stripWildcard(certName) == normalizedHost {
			return true
		}
	}
	return false
}

func stripWildcard(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.TrimPrefix(lower, "*.")
}

// ValidatePrivateKey validates that keyPEM is a valid PKCS#8 RSA or EC private key.
func ValidatePrivateKey(keyPEM string) error {
	if strings.TrimSpace(keyPEM) == "" {
		return errors.New("Private key content is empty")
	}
	if legacyPrivateKeyPattern.MatchString(keyPEM) {
		return errors.New("PKCS#1 format is not supported, please convert to PKCS#8 using: openssl pkcs8 -topk8 -nocrypt (-----BEGIN PRIVATE KEY-----)")
	}
	block, _ := pem.Decode([]byte(keyPEM))
	if block == nil || block.Type != "PRIVATE KEY" {
		return errors.New("Invalid private key format, expected PKCS#8 PEM (-----BEGIN PRIVATE KEY-----)")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return errors.New("Failed to parse private key (neither RSA nor EC)")
	}
	switch parsed.(type) {
	case *rsa.PrivateKey, *ecdsa.PrivateKey:
		return nil
	default:
		return errors.New("Failed to parse private key (neither RSA nor EC)")
	}
}
