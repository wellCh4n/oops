package registry

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wellch4n/oops/internal/domain"
)

func TestAnonymousRegistryReturnsTrueOnV2OK(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v2/" {
			http.NotFound(writer, request)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	validator := NewValidator()
	ok := validator.IsValid(context.Background(), &domain.ImageRepository{
		URL:      server.URL,
		Username: "oops",
		Password: "secret",
	})
	if !ok {
		t.Fatal("anonymous 200 should validate")
	}
}

func TestBasicAuthRegistryAcceptsValidCredentials(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		user, pass, ok := request.BasicAuth()
		if !ok || user != "oops" || pass != "secret" {
			writer.Header().Set("WWW-Authenticate", `Basic realm="registry"`)
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	validator := NewValidator()
	if !validator.IsValid(context.Background(), &domain.ImageRepository{
		URL:      server.URL,
		Username: "oops",
		Password: "secret",
	}) {
		t.Fatal("valid basic credentials should pass")
	}
	if validator.IsValid(context.Background(), &domain.ImageRepository{
		URL:      server.URL,
		Username: "oops",
		Password: "wrong",
	}) {
		t.Fatal("invalid basic credentials should fail")
	}
}

func TestBearerChallengeExchangesToken(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()

	mux.HandleFunc("/v2/", func(writer http.ResponseWriter, request *http.Request) {
		auth := request.Header.Get("Authorization")
		if auth == "Bearer good-token" {
			writer.WriteHeader(http.StatusOK)
			return
		}
		writer.Header().Set("WWW-Authenticate", `Bearer realm="`+server.URL+`/token",service="registry.test"`)
		writer.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("/token", func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("service") != "registry.test" {
			writer.WriteHeader(http.StatusBadRequest)
			return
		}
		user, pass, ok := request.BasicAuth()
		if !ok || user != "oops" || pass != "secret" {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(writer).Encode(map[string]string{"token": "good-token"})
	})

	validator := NewValidator()
	if !validator.IsValid(context.Background(), &domain.ImageRepository{
		URL:      server.URL,
		Username: "oops",
		Password: "secret",
	}) {
		t.Fatal("bearer challenge with valid credentials should pass")
	}
	if validator.IsValid(context.Background(), &domain.ImageRepository{
		URL:      server.URL,
		Username: "oops",
		Password: "wrong",
	}) {
		t.Fatal("bearer challenge with invalid credentials should fail")
	}
}

func TestIncompleteCredentialsAreRejected(t *testing.T) {
	validator := NewValidator()
	if validator.IsValid(context.Background(), &domain.ImageRepository{URL: "http://registry.example"}) {
		t.Fatal("missing username/password should fail")
	}
}

func TestRegistryHostWithoutSchemeIsAccepted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	host := strings.TrimPrefix(server.URL, "http://")
	validator := NewValidator()
	if !validator.IsValid(context.Background(), &domain.ImageRepository{
		URL:      host,
		Username: "oops",
		Password: "secret",
	}) {
		t.Fatal("host without scheme should validate")
	}
}

func TestParseWWWAuthenticateReadsQuotedRealmAndService(t *testing.T) {
	scheme, params := parseWWWAuthenticate(`Bearer realm="https://auth.example/token",service="registry.example"`)
	if scheme != "Bearer" {
		t.Fatalf("scheme = %s", scheme)
	}
	if params["realm"] != "https://auth.example/token" || params["service"] != "registry.example" {
		t.Fatalf("params = %#v", params)
	}
}
