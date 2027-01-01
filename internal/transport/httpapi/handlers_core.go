package httpapi

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/apperr"
	"github.com/wellch4n/oops/internal/cronexpr"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeSuccess(w, "ok")
}

func (h *Handler) features(w http.ResponseWriter, _ *http.Request) {
	if h.deps.Features == nil {
		writeSuccess(w, map[string]any{
			"feishu": false, "ide": false, "ideHost": nil, "ideHttps": false, "objectStorage": false,
		})
		return
	}
	writeSuccess(w, h.deps.Features.GetFeatures())
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if h.deps.Users == nil || h.deps.JWT == nil {
		writeFailure(w, "Invalid username or password")
		return
	}
	user, err := h.deps.Users.FindByUsernameOrEmail(r.Context(), req.Username)
	if err != nil {
		writeError(w, err)
		return
	}
	if user == nil || !h.deps.Users.CheckPassword(user, req.Password) {
		slog.Warn("User login failed", "username", req.Username, "reason", "invalid_credentials", "remoteAddr", r.RemoteAddr)
		writeFailure(w, "Invalid username or password")
		return
	}
	if !user.Enabled {
		slog.Warn("User login failed", "username", user.Username, "userId", user.ID, "reason", "account_disabled", "remoteAddr", r.RemoteAddr)
		writeFailure(w, "Account is disabled")
		return
	}
	token, err := h.deps.JWT.Generate(user.ID, user.Username, string(user.Role))
	if err != nil {
		writeError(w, err)
		return
	}
	setAuthCookie(w, r, token, h.authCookieMaxAge())
	slog.Info("User logged in", "userId", user.ID, "username", user.Username, "role", user.Role, "remoteAddr", r.RemoteAddr)
	writeSuccess(w, loginResponse{Token: token, ID: user.ID, Username: user.Username, Role: user.Role})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	clearAuthCookie(w, r)
	writeSuccess(w, true)
}

func (h *Handler) authCookieMaxAge() time.Duration {
	if h.deps.JWT != nil {
		return h.deps.JWT.Expiration()
	}
	return 7 * 24 * time.Hour
}

func (h *Handler) externalProviders(w http.ResponseWriter, _ *http.Request) {
	if h.deps.ExternalAccounts == nil {
		writeSuccess(w, []string{})
		return
	}
	writeSuccess(w, h.deps.ExternalAccounts.GetEnabledProviders())
}

func (h *Handler) externalRedirect(w http.ResponseWriter, r *http.Request) {
	if h.deps.ExternalAccounts == nil {
		writeError(w, apperr.New("External login is not available"))
		return
	}
	url, err := h.deps.ExternalAccounts.GetLoginURL(urlParam(r, "provider"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, url)
}

func (h *Handler) externalCallback(w http.ResponseWriter, r *http.Request) {
	if h.deps.ExternalAccounts == nil {
		writeError(w, apperr.New("External login is not available"))
		return
	}
	provider := urlParam(r, "provider")
	token, err := h.deps.ExternalAccounts.Authenticate(r.Context(), provider, queryString(r, "code"))
	if err != nil {
		slog.Warn("External login failed", "provider", provider, "remoteAddr", r.RemoteAddr, "error", err)
		writeError(w, err)
		return
	}
	setAuthCookie(w, r, token, h.authCookieMaxAge())
	slog.Info("External login succeeded", "provider", provider, "remoteAddr", r.RemoteAddr)
	writeSuccess(w, token)
}

func (h *Handler) externalCallbackRedirect(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(queryString(r, "code"))
	if code == "" {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}
	if h.deps.ExternalAccounts == nil {
		http.Redirect(w, r, "/login?error=callback_failed", http.StatusFound)
		return
	}
	provider := urlParam(r, "provider")
	token, err := h.deps.ExternalAccounts.Authenticate(r.Context(), provider, code)
	if err != nil {
		slog.Warn("External login failed", "provider", provider, "remoteAddr", r.RemoteAddr, "error", err)
		http.Redirect(w, r, "/login?error=callback_failed", http.StatusFound)
		return
	}
	setAuthCookie(w, r, token, h.authCookieMaxAge())
	slog.Info("External login succeeded", "provider", provider, "remoteAddr", r.RemoteAddr)
	http.Redirect(w, r, "/", http.StatusFound)
}

func (h *Handler) cronNext(w http.ResponseWriter, r *http.Request) {
	expression := queryString(r, "expression")
	if !cronexpr.IsValid(expression) {
		writeFailure(w, "Invalid cron expression")
		return
	}
	count := queryInt(r, "count", 1)
	if count < 1 {
		count = 1
	}
	if count > 5 {
		count = 5
	}
	runs, err := cronexpr.NextRuns(expression, time.Now(), count)
	if err != nil {
		writeFailure(w, "Invalid cron expression")
		return
	}
	formatted := make([]string, 0, len(runs))
	for _, run := range runs {
		formatted = append(formatted, run.Format("2006-01-02 15:04"))
	}
	writeSuccess(w, formatted)
}

func (h *Handler) searchApplications(w http.ResponseWriter, r *http.Request) {
	if h.deps.Applications == nil {
		writeError(w, missingService("Application service"))
		return
	}
	views, err := h.deps.Applications.SearchApplications(r.Context(), queryString(r, "keyword"), queryInt(r, "size", 5))
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]applicationResponse, 0, len(views))
	for _, view := range views {
		out = append(out, newApplicationResponse(view))
	}
	writeSuccess(w, out)
}

func (h *Handler) indexPipelines(w http.ResponseWriter, r *http.Request) {
	if h.deps.Indexes == nil {
		writeError(w, missingService("Index service"))
		return
	}
	var query pipelineQueryRequest
	if err := decodeJSON(r, &query); err != nil {
		writeError(w, err)
		return
	}
	list, err := h.deps.Indexes.QueryPipelines(r.Context(), query.Namespace, query.ApplicationName)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]pipelineResponse, 0, len(list))
	for _, item := range list {
		out = append(out, newPipelineIndexResponse(item))
	}
	writeSuccess(w, out)
}

func (h *Handler) indexApplications(w http.ResponseWriter, r *http.Request) {
	if h.deps.Indexes == nil {
		writeError(w, missingService("Index service"))
		return
	}
	var query applicationQueryRequest
	if err := decodeJSON(r, &query); err != nil {
		writeError(w, err)
		return
	}
	list, err := h.deps.Indexes.QueryApplications(r.Context(), query.Namespace, query.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]applicationIndexResponse, 0, len(list))
	for _, item := range list {
		out = append(out, newApplicationIndexResponse(item))
	}
	writeSuccess(w, out)
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request) {
	if h.deps.Users == nil {
		writeError(w, missingService("User service"))
		return
	}
	users, err := h.deps.Users.ListUsers(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]userResponse, 0, len(users))
	for _, user := range users {
		out = append(out, newUserResponse(user, false))
	}
	writeSuccess(w, out)
}

func (h *Handler) listUsersPage(w http.ResponseWriter, r *http.Request) {
	if h.deps.Users == nil {
		writeError(w, missingService("User service"))
		return
	}
	page, err := h.deps.Users.ListUsersPage(r.Context(), queryString(r, "keyword"), queryInt(r, "page", 1), queryInt(r, "size", 10))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, convertPage(page, func(user *domain.User) userResponse { return newUserResponse(user, false) }))
}

func (h *Handler) currentUser(w http.ResponseWriter, r *http.Request) {
	if h.deps.Users == nil {
		writeError(w, missingService("User service"))
		return
	}
	user, err := h.deps.Users.FindByID(r.Context(), currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	if user == nil {
		writeFailure(w, "User not found")
		return
	}
	writeSuccess(w, newUserResponse(user, true))
}

func (h *Handler) createUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if strings.TrimSpace(req.Username) == "" {
		writeFailure(w, "Username is required")
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		writeFailure(w, "Email is required")
		return
	}
	if _, err := h.deps.Users.CreateUser(r.Context(), req.Username, req.Email, req.Password, domain.UserRoleUser); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) updateUser(w http.ResponseWriter, r *http.Request) {
	var req updateUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Users.UpdateUser(r.Context(), urlParam(r, "id"), req.Role, req.Email, req.Password, req.Enabled); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) updateMyProfile(w http.ResponseWriter, r *http.Request) {
	var req updateMyProfileRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Users.UpdateMyProfile(r.Context(), currentPrincipal(r).UserID, req.Email); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) changeMyPassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Users.ChangeMyPassword(r.Context(), currentPrincipal(r).UserID, req.OldPassword, req.NewPassword); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) resetMyAccessToken(w http.ResponseWriter, r *http.Request) {
	token, err := h.deps.Users.ResetMyAccessToken(r.Context(), currentPrincipal(r).UserID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, token)
}

func (h *Handler) deleteUser(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Users.DeleteUser(r.Context(), urlParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) listNamespaces(w http.ResponseWriter, r *http.Request) {
	if h.deps.Namespaces == nil {
		writeError(w, missingService("Namespace service"))
		return
	}
	list, err := h.deps.Namespaces.GetNamespaces(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]namespaceResponse, 0, len(list))
	for _, ns := range list {
		out = append(out, newNamespaceResponse(ns))
	}
	writeSuccess(w, out)
}

func (h *Handler) createNamespace(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Namespaces.CreateNamespace(r.Context(), payload.Name, payload.Description); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) updateNamespace(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Namespaces.UpdateNamespace(r.Context(), payload.Name, payload.Description); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) listEnvironments(w http.ResponseWriter, r *http.Request) {
	h.writeEnvironments(w, r, !currentPrincipal(r).IsAdmin())
}

func (h *Handler) listOpenAPIEnvironments(w http.ResponseWriter, r *http.Request) {
	h.writeEnvironments(w, r, true)
}

func (h *Handler) writeEnvironments(w http.ResponseWriter, r *http.Request, redacted bool) {
	if h.deps.Environments == nil {
		writeError(w, missingService("Environment service"))
		return
	}
	list, err := h.deps.Environments.GetEnvironments(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]*environmentResponse, 0, len(list))
	for _, env := range list {
		out = append(out, newEnvironmentResponse(env, redacted))
	}
	writeSuccess(w, out)
}

func (h *Handler) getEnvironment(w http.ResponseWriter, r *http.Request) {
	if h.deps.Environments == nil {
		writeError(w, missingService("Environment service"))
		return
	}
	env, err := h.deps.Environments.GetEnvironmentByID(r.Context(), urlParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newEnvironmentResponse(env, !currentPrincipal(r).IsAdmin()))
}

type environmentPayload struct {
	Name                string                      `json:"name"`
	KubernetesApiServer *domain.KubernetesApiServer `json:"kubernetesApiServer"`
	WorkNamespace       string                      `json:"workNamespace"`
	BuildStorageClass   string                      `json:"buildStorageClass"`
	ImageRepository     *domain.ImageRepository     `json:"imageRepository"`
	GitCredential       *domain.GitCredential       `json:"gitCredential"`
}

func (p environmentPayload) toDomain() *domain.Environment {
	return &domain.Environment{
		Name:                p.Name,
		KubernetesApiServer: p.KubernetesApiServer,
		WorkNamespace:       p.WorkNamespace,
		BuildStorageClass:   p.BuildStorageClass,
		ImageRepository:     p.ImageRepository,
		GitCredential:       p.GitCredential,
	}
}

func (h *Handler) createEnvironment(w http.ResponseWriter, r *http.Request) {
	var payload environmentPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, err)
		return
	}
	saved, err := h.deps.Environments.CreateEnvironment(r.Context(), payload.toDomain())
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newEnvironmentResponse(saved, false))
}

func (h *Handler) updateEnvironmentCluster(w http.ResponseWriter, r *http.Request) {
	var payload environmentPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Environments.UpdateClusterConfig(r.Context(), urlParam(r, "id"), payload.toDomain()); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) updateEnvironmentCredentials(w http.ResponseWriter, r *http.Request) {
	var payload environmentPayload
	if err := decodeJSON(r, &payload); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Environments.UpdateCredentialConfig(r.Context(), urlParam(r, "id"), payload.toDomain()); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) deleteEnvironment(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Environments.DeleteEnvironment(r.Context(), urlParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) listDomains(w http.ResponseWriter, r *http.Request) {
	if h.deps.Domains == nil {
		writeError(w, missingService("Domain service"))
		return
	}
	list, err := h.deps.Domains.List(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]domainResponse, 0, len(list))
	for _, item := range list {
		out = append(out, newDomainResponse(item))
	}
	writeSuccess(w, out)
}

func (h *Handler) getDomain(w http.ResponseWriter, r *http.Request) {
	item, err := h.deps.Domains.Get(r.Context(), urlParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newDomainResponse(item))
}

func (h *Handler) createDomain(w http.ResponseWriter, r *http.Request) {
	if h.deps.Domains == nil {
		writeError(w, missingService("Domain service"))
		return
	}
	var cmd service.UpsertDomainCommand
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	item, err := h.deps.Domains.Create(r.Context(), cmd)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newDomainResponse(item))
}

func (h *Handler) updateDomain(w http.ResponseWriter, r *http.Request) {
	var cmd service.UpsertDomainCommand
	if err := decodeJSON(r, &cmd); err != nil {
		writeError(w, err)
		return
	}
	item, err := h.deps.Domains.Update(r.Context(), urlParam(r, "id"), cmd)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, newDomainResponse(item))
}

func (h *Handler) deleteDomain(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Domains.Delete(r.Context(), urlParam(r, "id")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) validateKubernetes(w http.ResponseWriter, r *http.Request) {
	var req service.KubernetesValidationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, h.deps.Environments.ValidateKubernetes(r.Context(), req))
}

func (h *Handler) createKubernetesNamespace(w http.ResponseWriter, r *http.Request) {
	var req service.KubernetesValidationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	if err := h.deps.Environments.CreateWorkNamespace(r.Context(), req); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) validateImageRepository(w http.ResponseWriter, r *http.Request) {
	var repo domain.ImageRepository
	if err := decodeJSON(r, &repo); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, h.deps.Environments.ValidateImageRepository(r.Context(), &repo))
}

func (h *Handler) listNodes(w http.ResponseWriter, r *http.Request) {
	if h.deps.Nodes == nil {
		writeError(w, missingService("Node service"))
		return
	}
	nodes, err := h.deps.Nodes.GetNodes(r.Context(), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, nodes)
}

func (h *Handler) listNodeMetrics(w http.ResponseWriter, r *http.Request) {
	metrics, err := h.deps.Nodes.GetNodeMetrics(r.Context(), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, metrics)
}

func (h *Handler) setNodeSchedulable(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Nodes.SetSchedulable(r.Context(), queryString(r, "environment"), urlParam(r, "name"), queryBool(r, "schedulable", false)); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}

func (h *Handler) resourceUsage(w http.ResponseWriter, r *http.Request) {
	if h.deps.ResourceUsage == nil {
		writeError(w, missingService("Resource usage service"))
		return
	}
	report, err := h.deps.ResourceUsage.GetEnvironmentUsage(r.Context(), queryString(r, "environment"), queryString(r, "range"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, report)
}

func (h *Handler) listServiceAccounts(w http.ResponseWriter, r *http.Request) {
	if h.deps.ServiceAccounts == nil {
		writeError(w, missingService("Service account service"))
		return
	}
	names, err := h.deps.ServiceAccounts.ListServiceAccountNames(r.Context(), urlParam(r, "namespace"), queryString(r, "environment"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, names)
}

func (h *Handler) listAssets(w http.ResponseWriter, r *http.Request) {
	if h.deps.Assets == nil {
		writeError(w, missingService("Asset service"))
		return
	}
	entries, err := h.deps.Assets.List(r.Context(), queryString(r, "path"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, entries)
}

func (h *Handler) createAssetUploadURL(w http.ResponseWriter, r *http.Request) {
	var req assetUploadRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, err)
		return
	}
	result, err := h.deps.Assets.CreateUploadURL(r.Context(), req.Path, req.FileName, req.ContentType, req.FileSize)
	if err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, result)
}

func (h *Handler) deleteAsset(w http.ResponseWriter, r *http.Request) {
	if err := h.deps.Assets.Delete(r.Context(), queryString(r, "key")); err != nil {
		writeError(w, err)
		return
	}
	writeSuccess(w, true)
}
