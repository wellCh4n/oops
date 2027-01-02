package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

var timestampPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d{1,9})?$`)

type memoryUsers struct {
	byID    map[string]*domain.User
	byName  map[string]*domain.User
	byEmail map[string]*domain.User
	byToken map[string]*domain.User
}

func newMemoryUsers(users ...*domain.User) *memoryUsers {
	store := &memoryUsers{
		byID:    map[string]*domain.User{},
		byName:  map[string]*domain.User{},
		byEmail: map[string]*domain.User{},
		byToken: map[string]*domain.User{},
	}
	for _, user := range users {
		store.put(user)
	}
	return store
}

func (m *memoryUsers) put(user *domain.User) {
	copyUser := *user
	m.byID[user.ID] = &copyUser
	m.byName[user.Username] = &copyUser
	if user.Email != "" {
		m.byEmail[user.Email] = &copyUser
	}
	if user.AccessToken != nil {
		m.byToken[*user.AccessToken] = &copyUser
	}
}

func (m *memoryUsers) FindByUsername(_ context.Context, username string) (*domain.User, error) {
	return m.byName[username], nil
}
func (m *memoryUsers) FindByID(_ context.Context, id string) (*domain.User, error) {
	return m.byID[id], nil
}
func (m *memoryUsers) FindByEmail(_ context.Context, email string) (*domain.User, error) {
	return m.byEmail[email], nil
}
func (m *memoryUsers) FindByAccessToken(_ context.Context, token string) (*domain.User, error) {
	return m.byToken[token], nil
}
func (m *memoryUsers) FindAllByIDs(_ context.Context, ids []string) ([]*domain.User, error) {
	out := make([]*domain.User, 0, len(ids))
	for _, id := range ids {
		if user := m.byID[id]; user != nil {
			out = append(out, user)
		}
	}
	return out, nil
}
func (m *memoryUsers) FindByUsernameOrEmail(_ context.Context, identifier string) (*domain.User, error) {
	if user := m.byName[identifier]; user != nil {
		return user, nil
	}
	return m.byEmail[identifier], nil
}
func (m *memoryUsers) Save(_ context.Context, user *domain.User) (*domain.User, error) {
	m.put(user)
	return user, nil
}
func (m *memoryUsers) FindAll(_ context.Context) ([]*domain.User, error) {
	out := make([]*domain.User, 0, len(m.byID))
	for _, user := range m.byID {
		out = append(out, user)
	}
	return out, nil
}
func (m *memoryUsers) FindPage(ctx context.Context, keyword string, page, size int) (domain.PageResult[*domain.User], error) {
	all, _ := m.FindAll(ctx)
	return domain.NewPageResult(all, int64(len(all)), size), nil
}
func (m *memoryUsers) DeleteByID(_ context.Context, id string) error {
	delete(m.byID, id)
	return nil
}
func (m *memoryUsers) ExistsByRole(_ context.Context, role domain.UserRole) (bool, error) {
	for _, user := range m.byID {
		if user.Role == role {
			return true, nil
		}
	}
	return false, nil
}
func (m *memoryUsers) CountEnabledByRole(_ context.Context, role domain.UserRole) (int64, error) {
	var count int64
	for _, user := range m.byID {
		if user.Role == role && user.Enabled {
			count++
		}
	}
	return count, nil
}

type testEnv struct {
	router http.Handler
	jwt    *crypto.JWTManager
	admin  *domain.User
	user   *domain.User
	token  string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	adminHash, err := crypto.HashPassword("admin123")
	if err != nil {
		t.Fatal(err)
	}
	userHash, err := crypto.HashPassword("user123")
	if err != nil {
		t.Fatal(err)
	}
	adminToken := "sk-oops-admin-token"
	userToken := "sk-oops-user-token"
	admin := &domain.User{
		ID: "aaaaaaaaaaaaaaaaaaaaaaaa", CreatedTime: time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.Local),
		Username: "admin", Email: "admin@oops.local", Password: adminHash, Role: domain.UserRoleAdmin,
		AccessToken: &adminToken, Enabled: true,
	}
	plain := &domain.User{
		ID: "bbbbbbbbbbbbbbbbbbbbbbbb", CreatedTime: time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local),
		Username: "alice", Email: "alice@oops.local", Password: userHash, Role: domain.UserRoleUser,
		AccessToken: &userToken, Enabled: true,
	}
	users := service.NewUserService(newMemoryUsers(admin, plain))
	jwt, err := crypto.NewJWTManager("0123456789abcdef0123456789abcdef", time.Hour)
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	cfg := config.Defaults()
	cfg.Agent.Prompt = "hello \"agent\""
	router := NewRouter(Deps{
		Config:   cfg,
		JWT:      jwt,
		Users:    users,
		Features: service.NewFeatureService(cfg),
	})
	token, err := jwt.Generate(admin.ID, admin.Username, string(admin.Role))
	if err != nil {
		t.Fatal(err)
	}
	return &testEnv{router: router, jwt: jwt, admin: admin, user: plain, token: token}
}

func (e *testEnv) do(method, path string, body any, headers map[string]string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode envelope: %v body=%s", err, rec.Body.String())
	}
	return payload
}

func TestHealthAndFeaturesArePublic(t *testing.T) {
	env := newTestEnv(t)
	health := env.do(http.MethodGet, "/api/health", nil, nil)
	if health.Code != http.StatusOK {
		t.Fatalf("health status %d", health.Code)
	}
	payload := decodeEnvelope(t, health)
	if payload["success"] != true || payload["message"] != nil || payload["data"] != "ok" {
		t.Fatalf("health envelope %#v", payload)
	}

	features := env.do(http.MethodGet, "/api/features", nil, nil)
	if features.Code != http.StatusOK {
		t.Fatalf("features status %d", features.Code)
	}
	feat := decodeEnvelope(t, features)
	if feat["success"] != true || feat["message"] != nil {
		t.Fatalf("features envelope %#v", feat)
	}
}

func TestLoginEnvelopeAndBadCredentials(t *testing.T) {
	env := newTestEnv(t)
	ok := env.do(http.MethodPost, "/api/auth/login", map[string]string{"username": "admin", "password": "admin123"}, nil)
	payload := decodeEnvelope(t, ok)
	if payload["success"] != true || payload["message"] != nil {
		t.Fatalf("login envelope %#v", payload)
	}
	data := payload["data"].(map[string]any)
	for _, field := range []string{"token", "id", "username", "role"} {
		if data[field] == nil || data[field] == "" {
			t.Fatalf("login missing %s", field)
		}
	}

	bad := env.do(http.MethodPost, "/api/auth/login", map[string]string{"username": "admin", "password": "nope"}, nil)
	if bad.Code != http.StatusOK {
		t.Fatalf("bad login status %d", bad.Code)
	}
	failed := decodeEnvelope(t, bad)
	if failed["success"] != false || failed["data"] != nil || failed["message"] == nil {
		t.Fatalf("bad login envelope %#v", failed)
	}
}

func TestJWTCookieAndQueryAuth(t *testing.T) {
	env := newTestEnv(t)
	unauth := env.do(http.MethodGet, "/api/users/me", nil, nil)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status %d", unauth.Code)
	}

	bearer := env.do(http.MethodGet, "/api/users/me", nil, map[string]string{"Authorization": "Bearer " + env.token})
	if bearer.Code != http.StatusOK {
		t.Fatalf("bearer status %d body=%s", bearer.Code, bearer.Body.String())
	}
	me := decodeEnvelope(t, bearer)
	if me["message"] != nil {
		t.Fatalf("success message must be null, got %#v", me["message"])
	}
	created := me["data"].(map[string]any)["createdTime"].(string)
	if !timestampPattern.MatchString(created) {
		t.Fatalf("createdTime %q is not naive", created)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/users/me", nil)
	req.AddCookie(&http.Cookie{Name: "auth_token", Value: env.token})
	cookieRec := httptest.NewRecorder()
	env.router.ServeHTTP(cookieRec, req)
	if cookieRec.Code != http.StatusOK {
		t.Fatalf("cookie status %d", cookieRec.Code)
	}

	query := env.do(http.MethodGet, "/api/users/me?token="+env.token, nil, nil)
	if query.Code != http.StatusOK {
		t.Fatalf("query token status %d", query.Code)
	}

	forged := env.do(http.MethodGet, "/api/users/me", nil, map[string]string{"Authorization": "Bearer not-a-real-token"})
	if forged.Code != http.StatusUnauthorized {
		t.Fatalf("forged token status %d", forged.Code)
	}
}

func TestOpenAPITokenAndHiddenRoutes(t *testing.T) {
	env := newTestEnv(t)
	missing := env.do(http.MethodGet, "/openapi/namespaces", nil, nil)
	if missing.Code != http.StatusUnauthorized {
		t.Fatalf("openapi missing token %d", missing.Code)
	}
	cookieOnly := httptest.NewRequest(http.MethodGet, "/openapi/namespaces", nil)
	cookieOnly.AddCookie(&http.Cookie{Name: "auth_token", Value: env.token})
	cookieRec := httptest.NewRecorder()
	env.router.ServeHTTP(cookieRec, cookieOnly)
	if cookieRec.Code != http.StatusUnauthorized {
		t.Fatalf("openapi must ignore cookie, got %d", cookieRec.Code)
	}

	ok := env.do(http.MethodGet, "/openapi/skill/oops.py/hash", nil, map[string]string{"Authorization": "Bearer " + *env.admin.AccessToken})
	if ok.Code != http.StatusOK {
		t.Fatalf("openapi hash status %d body=%s", ok.Code, ok.Body.String())
	}

	hidden := env.do(http.MethodDelete, "/openapi/namespaces/ns/applications/app", nil, map[string]string{"Authorization": "Bearer " + *env.admin.AccessToken})
	if hidden.Code != http.StatusMethodNotAllowed {
		t.Fatalf("hidden delete status %d", hidden.Code)
	}
	hiddenMigrate := env.do(http.MethodPost, "/openapi/namespaces/ns/applications/app/namespace-migration", map[string]string{"targetNamespace": "other"}, map[string]string{"Authorization": "Bearer " + *env.admin.AccessToken})
	if hiddenMigrate.Code != http.StatusMethodNotAllowed {
		t.Fatalf("hidden migrate status %d", hiddenMigrate.Code)
	}
}

func TestAdminOnlyForbidden(t *testing.T) {
	env := newTestEnv(t)
	userJWT, err := env.jwt.Generate(env.user.ID, env.user.Username, string(env.user.Role))
	if err != nil {
		t.Fatal(err)
	}
	rec := env.do(http.MethodPost, "/api/users", map[string]string{"username": "bob", "email": "bob@oops.local", "password": "x"}, map[string]string{"Authorization": "Bearer " + userJWT})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin create user status %d", rec.Code)
	}
	admin := env.do(http.MethodPost, "/api/users", map[string]string{"username": "bob", "email": "bob@oops.local", "password": "secret"}, map[string]string{"Authorization": "Bearer " + env.token})
	if admin.Code == http.StatusForbidden {
		t.Fatalf("admin should not be forbidden")
	}
}

func TestCronPreviewAndSkillScript(t *testing.T) {
	env := newTestEnv(t)
	cron := env.do(http.MethodGet, "/api/cron/next?expression=0%20*%20*%20*%20*&count=2", nil, map[string]string{"Authorization": "Bearer " + env.token})
	if cron.Code != http.StatusOK {
		t.Fatalf("cron status %d body=%s", cron.Code, cron.Body.String())
	}
	payload := decodeEnvelope(t, cron)
	runs := payload["data"].([]any)
	if len(runs) != 2 {
		t.Fatalf("expected 2 cron runs, got %#v", runs)
	}

	hashRec := env.do(http.MethodGet, "/openapi/skill/oops.py/hash", nil, map[string]string{"Authorization": "Bearer " + *env.admin.AccessToken})
	sourceRec := env.do(http.MethodGet, "/openapi/skill/oops.py", nil, map[string]string{"Authorization": "Bearer " + *env.admin.AccessToken})
	if hashRec.Header().Get("Cache-Control") != "no-store" || sourceRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("skill cache headers hash=%q source=%q", hashRec.Header().Get("Cache-Control"), sourceRec.Header().Get("Cache-Control"))
	}
	if !strings.Contains(sourceRec.Body.String(), `SERVER_PROMPT = "hello \"agent\""`) {
		t.Fatalf("prompt was not injected: %s", sourceRec.Body.String()[:200])
	}
	sum := sha256.Sum256(sourceRec.Body.Bytes())
	if hashRec.Body.String() != hex.EncodeToString(sum[:]) {
		t.Fatalf("hash mismatch")
	}
}

func TestLocalTimestampFormatting(t *testing.T) {
	stamp := NewLocalTimestamp(time.Date(2026, 3, 4, 5, 6, 7, 123456789, time.FixedZone("CST", 8*3600)))
	raw, err := json.Marshal(stamp)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Trim(string(raw), `"`)
	if !timestampPattern.MatchString(got) {
		t.Fatalf("timestamp %q", got)
	}
	if strings.Contains(got, "Z") || strings.Contains(got, "+") {
		t.Fatalf("timestamp has zone: %q", got)
	}
}

func TestCORSAndRegisteredAPIRoutes(t *testing.T) {
	env := newTestEnv(t)
	req := httptest.NewRequest(http.MethodOptions, "/api/health", nil)
	req.Header.Set("Origin", "http://localhost:3000")
	rec := httptest.NewRecorder()
	env.router.ServeHTTP(rec, req)
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:3000" {
		t.Fatalf("cors origin %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
	if rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("cors credentials missing")
	}

	mux, ok := env.router.(chi.Router)
	if !ok {
		t.Fatal("router is not chi.Router")
	}
	registered := map[string]struct{}{}
	if err := chi.Walk(mux, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+route] = struct{}{}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	required := []string{
		"GET /api/health",
		"GET /api/features",
		"POST /api/auth/login",
		"GET /api/cron/next",
		"GET /api/assets",
		"DELETE /api/assets",
		"GET /api/domains",
		"GET /api/environments",
		"GET /api/namespaces/{namespace}/applications",
		"GET /api/namespaces/{namespace}/applications/{name}",
		"GET /api/namespaces/{namespace}/applications/{name}/pipelines/{id}/log",
		"GET /api/namespaces/{namespace}/applications/{name}/pipelines/{id}/steps/watch",
		"GET /api/namespaces/{namespace}/applications/{name}/pods/{pod}/log",
		"GET /api/namespaces/{namespace}/applications/{name}/status/watch",
		"PUT /api/namespaces/{namespace}/applications/{name}/pipelines/{id}/deploy",
		"POST /api/namespaces/{namespace}/applications/{name}/pipelines/{id}/rollout",
		"GET /api/sandbox/instances/{id}",
		"GET /openapi/skill/oops.py",
		"GET /openapi/skill/oops.py/hash",
		"GET /openapi/environments",
		"DELETE /openapi/namespaces/{namespace}/applications/{name}",
		"GET /api/namespaces/{namespace}/applications/{name}/pods/{pod}/terminal",
		"GET /api/sandbox/instances/{sandboxId}/terminal",
		"GET /openapi/sandbox/instances/{sandboxId}/terminal",
		"GET /api/resources/usage",
		"GET /api/nodes/metrics",
		"GET /api/namespaces/{namespace}/applications/{name}/pods/{pod}/log/download",
		"GET /api/namespaces/{namespace}/applications/{name}/pods/{pod}/log/retention",
	}
	for _, key := range required {
		if _, ok := registered[key]; !ok {
			t.Errorf("missing route %s", key)
		}
	}

	apiRoutes := [][2]string{
		{"DELETE", "/api/assets"},
		{"DELETE", "/api/domains/{id}"},
		{"DELETE", "/api/environments/{id}"},
		{"DELETE", "/api/namespaces/{namespace}/applications/{name}"},
		{"DELETE", "/api/namespaces/{namespace}/applications/{application}/ides/{name}"},
		{"DELETE", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files"},
		{"DELETE", "/api/sandbox/instances/{id}"},
		{"DELETE", "/api/sandbox/instances/{id}/files"},
		{"DELETE", "/api/users/{id}"},
		{"GET", "/api/assets"},
		{"GET", "/api/auth/external/providers"},
		{"GET", "/api/cron/next"},
		{"GET", "/api/domains"},
		{"GET", "/api/domains/{id}"},
		{"GET", "/api/environments"},
		{"GET", "/api/environments/{id}"},
		{"GET", "/api/features"},
		{"GET", "/api/health"},
		{"GET", "/api/namespaces"},
		{"GET", "/api/namespaces/{namespace}/applications"},
		{"GET", "/api/namespaces/{namespace}/applications/active-deployments"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/branches"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/branches/commit"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/build/config"},
		{"GET", "/api/namespaces/{namespace}/applications/{applicationName}/configmaps"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/current-image"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/environments"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/events"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/expert-config"},
		{"GET", "/api/namespaces/{namespace}/applications/{application}/ides"},
		{"GET", "/api/namespaces/{namespace}/applications/{application}/ides/config/default"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/last-successful-pipeline"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/metrics"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/metrics/history"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pipelines"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pipelines/{id}"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pipelines/{id}/log"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pipelines/{id}/steps/watch"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files/content"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files/download"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/log"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/resources"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/runtime-spec"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/service"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/service/cluster-domain"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/service/host-check"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/status"},
		{"GET", "/api/namespaces/{namespace}/applications/{name}/status/watch"},
		{"GET", "/api/namespaces/{namespace}/service-accounts"},
		{"GET", "/api/nodes"},
		{"GET", "/api/sandbox/images"},
		{"GET", "/api/sandbox/instances"},
		{"GET", "/api/sandbox/instances/{id}"},
		{"GET", "/api/sandbox/instances/{id}/files"},
		{"GET", "/api/sandbox/instances/{id}/files/content"},
		{"GET", "/api/sandbox/instances/{id}/files/download"},
		{"GET", "/api/search/applications"},
		{"GET", "/api/users"},
		{"GET", "/api/users/me"},
		{"GET", "/api/users/page"},
		{"POST", "/api/assets/upload-url"},
		{"POST", "/api/auth/login"},
		{"POST", "/api/domains"},
		{"POST", "/api/environments"},
		{"POST", "/api/image-repositories/validations"},
		{"POST", "/api/index/applications"},
		{"POST", "/api/index/pipelines"},
		{"POST", "/api/kubernetes/namespaces"},
		{"POST", "/api/kubernetes/validations"},
		{"POST", "/api/namespaces"},
		{"POST", "/api/namespaces/{namespace}/applications"},
		{"POST", "/api/namespaces/{namespace}/applications/{name}/deployments"},
		{"POST", "/api/namespaces/{namespace}/applications/{name}/deployments/source-upload"},
		{"POST", "/api/namespaces/{namespace}/applications/{application}/ides"},
		{"POST", "/api/namespaces/{namespace}/applications/{name}/namespace-migration"},
		{"POST", "/api/namespaces/{namespace}/applications/{name}/pipelines/{id}/rollback"},
		{"POST", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files/directory"},
		{"POST", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files/rename"},
		{"POST", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files/upload"},
		{"POST", "/api/nodes/{name}/schedulable"},
		{"POST", "/api/sandbox/executions"},
		{"POST", "/api/sandbox/instances"},
		{"POST", "/api/sandbox/instances/{id}/exec"},
		{"POST", "/api/sandbox/instances/{id}/files/directory"},
		{"POST", "/api/sandbox/instances/{id}/files/rename"},
		{"POST", "/api/sandbox/instances/{id}/files/upload"},
		{"POST", "/api/users"},
		{"POST", "/api/users/me/access-token/reset"},
		{"PUT", "/api/domains/{id}"},
		{"PUT", "/api/environments/{id}/cluster"},
		{"PUT", "/api/environments/{id}/credentials"},
		{"PUT", "/api/namespaces"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/build/config"},
		{"PUT", "/api/namespaces/{namespace}/applications/{applicationName}/configmaps"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/environments"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/expert-config"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/pipelines/{id}/deploy"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/pipelines/{id}/stop"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files/content"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/restart"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/runtime-spec"},
		{"PUT", "/api/namespaces/{namespace}/applications/{name}/service"},
		{"PUT", "/api/sandbox/instances/{id}/files/content"},
		{"PUT", "/api/users/me"},
		{"PUT", "/api/users/me/password"},
		{"PUT", "/api/users/{id}"},
	}
	if len(apiRoutes) != 109 {
		t.Fatalf("expected 109 api routes in fixture, got %d", len(apiRoutes))
	}
	for _, route := range apiRoutes {
		key := route[0] + " " + route[1]
		if _, ok := registered[key]; !ok {
			t.Errorf("routes.json contract missing %s", key)
		}
	}
}

func TestDisabledUserIsUnauthorized(t *testing.T) {
	env := newTestEnv(t)
	env.user.Enabled = false
	// rebuild with disabled user
	adminHash, _ := crypto.HashPassword("admin123")
	userHash, _ := crypto.HashPassword("user123")
	adminToken := "sk-oops-admin-token"
	admin := &domain.User{ID: env.admin.ID, Username: "admin", Password: adminHash, Role: domain.UserRoleAdmin, AccessToken: &adminToken, Enabled: true}
	disabled := &domain.User{ID: env.user.ID, Username: "alice", Password: userHash, Role: domain.UserRoleUser, Enabled: false}
	users := service.NewUserService(newMemoryUsers(admin, disabled))
	router := NewRouter(Deps{JWT: env.jwt, Users: users, Features: service.NewFeatureService(config.Defaults())})
	token, _ := env.jwt.Generate(disabled.ID, disabled.Username, string(disabled.Role))
	req := httptest.NewRequest(http.MethodGet, "/api/users/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled user status %d", rec.Code)
	}
}

func TestAuthCookieLifecycle(t *testing.T) {
	env := newTestEnv(t)

	// 1. Login over plain HTTP sets HttpOnly SameSite=Lax non-Secure cookie and preserves JSON response.
	body := bytes.NewBufferString(`{"username":"admin","password":"admin123"}`)
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	loginRec := httptest.NewRecorder()
	env.router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status %d", loginRec.Code)
	}
	var authCookie *http.Cookie
	for _, c := range loginRec.Result().Cookies() {
		if c.Name == authCookieName {
			authCookie = c
		}
	}
	if authCookie == nil {
		t.Fatalf("expected %s cookie on login", authCookieName)
	}
	if !authCookie.HttpOnly || authCookie.SameSite != http.SameSiteLaxMode || authCookie.Path != "/" {
		t.Fatalf("unexpected cookie attributes: %+v", authCookie)
	}
	if authCookie.Secure {
		t.Fatalf("expected non-Secure cookie on plain HTTP request")
	}
	if authCookie.MaxAge != 3600 {
		t.Fatalf("expected MaxAge 3600 matching JWT expiration, got %d", authCookie.MaxAge)
	}

	// 2. Login behind HTTPS reverse proxy sets Secure flag.
	httpsBody := bytes.NewBufferString(`{"username":"admin","password":"admin123"}`)
	httpsReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", httpsBody)
	httpsReq.Header.Set("X-Forwarded-Proto", "https, http")
	httpsRec := httptest.NewRecorder()
	env.router.ServeHTTP(httpsRec, httpsReq)
	var httpsCookie *http.Cookie
	for _, c := range httpsRec.Result().Cookies() {
		if c.Name == authCookieName {
			httpsCookie = c
		}
	}
	if httpsCookie == nil || !httpsCookie.Secure {
		t.Fatalf("expected Secure cookie when X-Forwarded-Proto is https")
	}

	// 3. Cookie alone authenticates protected API calls (no Authorization header).
	meReq := httptest.NewRequest(http.MethodGet, "/api/users/me", nil)
	meReq.AddCookie(authCookie)
	meRec := httptest.NewRecorder()
	env.router.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("cookie auth /api/users/me status %d: %s", meRec.Code, meRec.Body.String())
	}

	// 4. Invalid cookie returns 401 and clears the cookie so client cannot redirect-loop.
	badReq := httptest.NewRequest(http.MethodGet, "/api/users/me", nil)
	badReq.AddCookie(&http.Cookie{Name: authCookieName, Value: "invalid.jwt.token"})
	badRec := httptest.NewRecorder()
	env.router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized {
		t.Fatalf("invalid cookie status %d", badRec.Code)
	}
	var clearedOn401 *http.Cookie
	for _, c := range badRec.Result().Cookies() {
		if c.Name == authCookieName {
			clearedOn401 = c
		}
	}
	if clearedOn401 == nil || clearedOn401.MaxAge >= 0 || !clearedOn401.HttpOnly {
		t.Fatalf("expected invalid auth cookie to be cleared on 401, got %+v", clearedOn401)
	}

	// 5. Logout clears the HttpOnly cookie even without auth.
	logoutReq := httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	logoutRec := httptest.NewRecorder()
	env.router.ServeHTTP(logoutRec, logoutReq)
	if logoutRec.Code != http.StatusOK {
		t.Fatalf("logout status %d", logoutRec.Code)
	}
	var clearedCookie *http.Cookie
	for _, c := range logoutRec.Result().Cookies() {
		if c.Name == authCookieName {
			clearedCookie = c
		}
	}
	if clearedCookie == nil || clearedCookie.MaxAge >= 0 || !clearedCookie.HttpOnly {
		t.Fatalf("expected logout to clear HttpOnly auth cookie, got %+v", clearedCookie)
	}

	// 6. GET external callback without code redirects cleanly to /login.
	cbReq := httptest.NewRequest(http.MethodGet, "/api/auth/external/feishu/callback", nil)
	cbRec := httptest.NewRecorder()
	env.router.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "/login" {
		t.Fatalf("expected redirect to /login, got %d %q", cbRec.Code, cbRec.Header().Get("Location"))
	}

	// 7. GET external callback when provider service unavailable redirects to /login?error=...
	cbErrReq := httptest.NewRequest(http.MethodGet, "/api/auth/external/feishu/callback?code=abc", nil)
	cbErrRec := httptest.NewRecorder()
	env.router.ServeHTTP(cbErrRec, cbErrReq)
	if cbErrRec.Code != http.StatusFound || !strings.HasPrefix(cbErrRec.Header().Get("Location"), "/login?error=") {
		t.Fatalf("expected redirect to /login?error=..., got %d %q", cbErrRec.Code, cbErrRec.Header().Get("Location"))
	}
}
