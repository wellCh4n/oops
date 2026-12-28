package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/domain"
)

const registryTimeout = 5 * time.Second

// Validator checks OCI/Docker Registry v2 credentials.
type Validator struct {
	httpClient *http.Client
}

// NewValidator constructs a registry credential validator.
func NewValidator() *Validator {
	return &Validator{
		httpClient: &http.Client{Timeout: registryTimeout},
	}
}

// IsValid reports whether the registry accepts the supplied credentials.
// Incomplete credentials (missing url, username or password) are rejected,
// matching Java's image repository validation.
func (v *Validator) IsValid(ctx context.Context, repo *domain.ImageRepository) bool {
	if repo == nil || !repo.HasCredentials() {
		return false
	}
	ok, err := v.Validate(ctx, repo)
	return err == nil && ok
}

// Validate performs GET /v2/ and, on a Bearer challenge, exchanges credentials
// at the advertised realm before retrying.
func (v *Validator) Validate(ctx context.Context, repo *domain.ImageRepository) (bool, error) {
	if repo == nil || strings.TrimSpace(repo.URL) == "" {
		return false, nil
	}
	candidates, err := registryBaseURLs(repo.URL)
	if err != nil {
		return false, nil
	}

	client := v.httpClient
	if client == nil {
		client = NewValidator().httpClient
	}

	var lastErr error
	for _, base := range candidates {
		ok, err := v.probe(ctx, client, base, repo.Username, repo.Password)
		if err != nil {
			lastErr = err
			continue
		}
		return ok, nil
	}
	if lastErr != nil {
		return false, lastErr
	}
	return false, nil
}

func (v *Validator) probe(ctx context.Context, client *http.Client, base, username, password string) (bool, error) {
	endpoint := strings.TrimRight(base, "/") + "/v2/"
	resp, err := doRegistryRequest(ctx, client, endpoint, username, password, "")
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return false, nil
	}

	challenge := resp.Header.Get("WWW-Authenticate")
	scheme, params := parseWWWAuthenticate(challenge)
	switch strings.ToLower(scheme) {
	case "basic":
		retry, err := doRegistryRequest(ctx, client, endpoint, username, password, "basic")
		if err != nil {
			return false, err
		}
		defer retry.Body.Close()
		io.Copy(io.Discard, retry.Body)
		return retry.StatusCode == http.StatusOK, nil
	case "bearer":
		token, err := exchangeBearerToken(ctx, client, params, username, password)
		if err != nil || token == "" {
			return false, err
		}
		retry, err := doRegistryRequest(ctx, client, endpoint, "", "", "bearer:"+token)
		if err != nil {
			return false, err
		}
		defer retry.Body.Close()
		io.Copy(io.Discard, retry.Body)
		return retry.StatusCode == http.StatusOK, nil
	default:
		if username != "" || password != "" {
			retry, err := doRegistryRequest(ctx, client, endpoint, username, password, "basic")
			if err != nil {
				return false, err
			}
			defer retry.Body.Close()
			io.Copy(io.Discard, retry.Body)
			return retry.StatusCode == http.StatusOK, nil
		}
		return false, nil
	}
}

func doRegistryRequest(ctx context.Context, client *http.Client, endpoint, username, password, authMode string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	switch {
	case strings.HasPrefix(authMode, "bearer:"):
		req.Header.Set("Authorization", "Bearer "+strings.TrimPrefix(authMode, "bearer:"))
	case authMode == "basic" || (authMode == "" && (username != "" || password != "")):
		req.SetBasicAuth(username, password)
	}
	return client.Do(req)
}

func exchangeBearerToken(ctx context.Context, client *http.Client, params map[string]string, username, password string) (string, error) {
	realm := strings.TrimSpace(params["realm"])
	if realm == "" {
		return "", fmt.Errorf("bearer challenge missing realm")
	}
	tokenURL, err := url.Parse(realm)
	if err != nil {
		return "", err
	}
	query := tokenURL.Query()
	if service := strings.TrimSpace(params["service"]); service != "" {
		query.Set("service", service)
	}
	if scope := strings.TrimSpace(params["scope"]); scope != "" {
		query.Set("scope", scope)
	}
	tokenURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, tokenURL.String(), nil)
	if err != nil {
		return "", err
	}
	if username != "" || password != "" {
		req.SetBasicAuth(username, password)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil
	}
	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	if payload.Token != "" {
		return payload.Token, nil
	}
	return payload.AccessToken, nil
}

func parseWWWAuthenticate(header string) (string, map[string]string) {
	header = strings.TrimSpace(header)
	if header == "" {
		return "", nil
	}
	scheme, rest, found := strings.Cut(header, " ")
	params := make(map[string]string)
	if !found {
		return scheme, params
	}
	for _, part := range splitAuthParams(rest) {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		params[strings.ToLower(strings.TrimSpace(key))] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	return scheme, params
}

func splitAuthParams(rest string) []string {
	parts := make([]string, 0)
	var current strings.Builder
	inQuotes := false
	for _, char := range rest {
		switch char {
		case '"':
			inQuotes = !inQuotes
			current.WriteRune(char)
		case ',':
			if inQuotes {
				current.WriteRune(char)
			} else {
				if piece := strings.TrimSpace(current.String()); piece != "" {
					parts = append(parts, piece)
				}
				current.Reset()
			}
		default:
			current.WriteRune(char)
		}
	}
	if piece := strings.TrimSpace(current.String()); piece != "" {
		parts = append(parts, piece)
	}
	return parts
}

func registryBaseURLs(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, fmt.Errorf("empty registry url")
	}
	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Host == "" {
			return nil, fmt.Errorf("invalid registry url")
		}
		return []string{parsed.Scheme + "://" + parsed.Host}, nil
	}
	host := strings.TrimRight(trimmed, "/")
	return []string{"https://" + host, "http://" + host}, nil
}
