package httpapi

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/service"
)

// UploadStorage is the minimal object storage surface used by deployment source uploads.
type UploadStorage interface {
	IsEnabled() bool
	CreateUpload(ctx context.Context, namespace, appName string, cmd domain.ObjectStorageUploadCommand) (*domain.ObjectStorageUploadResult, error)
}

// TerminalOpener opens an interactive container TTY session.
type TerminalOpener interface {
	Open(ctx context.Context, env *domain.Environment, namespace, podName, container string, sink domain.StreamSink) (domain.TerminalSession, error)
}

// Deps holds every collaborator the HTTP router needs.
type Deps struct {
	Config              *config.Config
	JWT                 *crypto.JWTManager
	Users               *service.UserService
	ExternalAccounts    *service.ExternalAccountService
	Namespaces          *service.NamespaceService
	Environments        *service.EnvironmentService
	Domains             *service.DomainService
	Features            *service.FeatureService
	Applications        *service.ApplicationService
	Deployments         *service.DeploymentService
	Pipelines           *service.PipelineService
	ConfigMaps          *service.ConfigMapService
	NamespaceMigrations *service.NamespaceMigrationService
	Indexes             *service.IndexService
	GitBranches         *service.GitBranchService
	PodFiles            *service.PodFileSystemService
	MetricHistory       *service.PodMetricHistoryService
	Nodes               *service.NodeService
	ServiceAccounts     *service.ServiceAccountService
	ResourceUsage       *service.ResourceUsageService
	IDEs                *service.IDEService
	Assets              *service.StaticAssetService
	Sandboxes           *service.SandboxService
	ObjectStorage       UploadStorage
	Terminals           TerminalOpener
	MCPHandler          http.Handler
	ShutdownCtx         context.Context
}

// Handler serves the OOPS HTTP API.
type Handler struct {
	deps  Deps
	skill *skillScript
}

// NewRouter builds the complete HTTP/REST + OpenAPI + SkillScript + WebSocket router.
func NewRouter(deps Deps) http.Handler {
	prompt := ""
	if deps.Config != nil {
		prompt = deps.Config.Agent.Prompt
	}
	skill, err := loadSkillScript(prompt)
	if err != nil {
		skill = &skillScript{source: []byte{}, hash: ""}
	}
	h := &Handler{deps: deps, skill: skill}

	r := chi.NewRouter()
	r.Use(corsMiddleware)
	r.Use(requestLoggingMiddleware)

	r.Get("/api/health", h.health)
	r.Get("/api/features", h.features)
	r.Post("/api/auth/login", h.login)
	r.Post("/api/auth/logout", h.logout)
	r.Get("/api/auth/external/providers", h.externalProviders)
	r.Get("/api/auth/external/{provider}/redirect", h.externalRedirect)
	r.Get("/api/auth/external/{provider}/callback", h.externalCallbackRedirect)
	r.Post("/api/auth/external/{provider}/callback", h.externalCallback)

	r.Group(func(r chi.Router) {
		r.Use(jwtAuthMiddleware(deps.JWT, deps.Users))
		h.mountAPI(r)
	})

	r.Group(func(r chi.Router) {
		r.Use(openAPIAuthMiddleware(deps.Users))
		h.mountOpenAPI(r)
		if deps.MCPHandler != nil {
			r.Handle("/mcp", deps.MCPHandler)
			r.Handle("/mcp/*", deps.MCPHandler)
		}
	})

	return r
}

func (h *Handler) mountAPI(r chi.Router) {
	r.Get("/api/cron/next", h.cronNext)
	r.Get("/api/search/applications", h.searchApplications)
	r.Post("/api/index/pipelines", h.indexPipelines)
	r.Post("/api/index/applications", h.indexApplications)

	r.Get("/api/users", h.listUsers)
	r.Get("/api/users/page", h.listUsersPage)
	r.Get("/api/users/me", h.currentUser)
	r.Put("/api/users/me", h.updateMyProfile)
	r.Put("/api/users/me/password", h.changeMyPassword)
	r.Post("/api/users/me/access-token/reset", h.resetMyAccessToken)
	r.Post("/api/users", requireAdmin(h.createUser))
	r.Put("/api/users/{id}", requireAdmin(h.updateUser))
	r.Delete("/api/users/{id}", requireAdmin(h.deleteUser))

	r.Get("/api/namespaces", h.listNamespaces)
	r.Post("/api/namespaces", requireAdmin(h.createNamespace))
	r.Put("/api/namespaces", requireAdmin(h.updateNamespace))

	r.Get("/api/environments", h.listEnvironments)
	r.Get("/api/environments/{id}", h.getEnvironment)
	r.Post("/api/environments", requireAdmin(h.createEnvironment))
	r.Put("/api/environments/{id}/cluster", requireAdmin(h.updateEnvironmentCluster))
	r.Put("/api/environments/{id}/credentials", requireAdmin(h.updateEnvironmentCredentials))
	r.Delete("/api/environments/{id}", requireAdmin(h.deleteEnvironment))

	r.Get("/api/domains", h.listDomains)
	r.Get("/api/domains/{id}", h.getDomain)
	r.Post("/api/domains", requireAdmin(h.createDomain))
	r.Put("/api/domains/{id}", requireAdmin(h.updateDomain))
	r.Delete("/api/domains/{id}", requireAdmin(h.deleteDomain))

	r.Post("/api/kubernetes/validations", requireAdmin(h.validateKubernetes))
	r.Post("/api/kubernetes/namespaces", requireAdmin(h.createKubernetesNamespace))
	r.Post("/api/image-repositories/validations", requireAdmin(h.validateImageRepository))

	r.Get("/api/nodes", h.listNodes)
	r.Get("/api/nodes/metrics", h.listNodeMetrics)
	r.Post("/api/nodes/{name}/schedulable", requireAdmin(h.setNodeSchedulable))

	r.Get("/api/resources/usage", h.resourceUsage)
	r.Get("/api/namespaces/{namespace}/service-accounts", h.listServiceAccounts)

	r.Get("/api/assets", h.listAssets)
	r.Post("/api/assets/upload-url", h.createAssetUploadURL)
	r.Delete("/api/assets", requireAdmin(h.deleteAsset))

	h.mountApplications(r, "/api", false)
	h.mountPipelines(r, "/api")
	h.mountDeployments(r, "/api")
	h.mountConfigMaps(r, "/api")
	h.mountPodFiles(r)
	h.mountIDEs(r)
	h.mountSandbox(r, "/api")

	r.Get("/api/namespaces/{namespace}/applications/{name}/pods/{pod}/terminal", h.applicationTerminal)
	r.Get("/api/sandbox/instances/{sandboxId}/terminal", h.sandboxTerminal)
}

func (h *Handler) mountOpenAPI(r chi.Router) {
	r.Get("/openapi/namespaces", h.listNamespaces)
	r.Get("/openapi/environments", h.listOpenAPIEnvironments)
	r.Get("/openapi/domains", h.listDomains)
	r.Get("/openapi/skill/oops.py/hash", h.skillHash)
	r.Get("/openapi/skill/oops.py", h.skillSource)

	h.mountApplications(r, "/openapi", true)
	h.mountPipelines(r, "/openapi")
	h.mountDeployments(r, "/openapi")
	h.mountConfigMaps(r, "/openapi")
	h.mountSandbox(r, "/openapi")
	r.Get("/openapi/sandbox/instances/{sandboxId}/terminal", h.sandboxTerminal)
}

func (h *Handler) mountApplications(r chi.Router, prefix string, openAPI bool) {
	base := prefix + "/namespaces/{namespace}/applications"
	r.Get(base, h.listApplications)
	r.Get(base+"/active-deployments", h.activeDeployments)
	r.Post(base, h.createApplication)
	r.Get(base+"/{name}", h.getApplication)
	r.Put(base+"/{name}", h.updateApplication)
	if openAPI {
		r.Delete(base+"/{name}", methodNotAllowed)
		r.Post(base+"/{name}/namespace-migration", methodNotAllowed)
	} else {
		r.Delete(base+"/{name}", h.deleteApplication)
		r.Post(base+"/{name}/namespace-migration", h.migrateNamespace)
	}
	r.Get(base+"/{name}/build/config", h.getBuildConfig)
	r.Put(base+"/{name}/build/config", h.updateBuildConfig)
	r.Get(base+"/{name}/branches", h.listBranches)
	r.Get(base+"/{name}/branches/commit", h.getBranchCommit)
	r.Get(base+"/{name}/runtime-spec", h.getRuntimeSpec)
	r.Put(base+"/{name}/runtime-spec", h.updateRuntimeSpec)
	r.Get(base+"/{name}/expert-config", h.getExpertConfig)
	r.Put(base+"/{name}/expert-config", h.updateExpertConfig)
	r.Get(base+"/{name}/resources", h.getApplicationResources)
	r.Get(base+"/{name}/metrics", h.getApplicationMetrics)
	r.Get(base+"/{name}/metrics/history", h.getApplicationMetricsHistory)
	r.Get(base+"/{name}/environments", h.getApplicationEnvironments)
	r.Put(base+"/{name}/environments", h.updateApplicationEnvironments)
	r.Get(base+"/{name}/last-successful-pipeline", h.getLastSuccessfulPipeline)
	r.Get(base+"/{name}/service", h.getServiceConfig)
	r.Put(base+"/{name}/service", h.updateServiceConfig)
	r.Get(base+"/{name}/service/host-check", h.checkServiceHost)
	r.Get(base+"/{name}/service/cluster-domain", h.getClusterDomain)
	r.Get(base+"/{name}/status", h.getApplicationStatus)
	r.Get(base+"/{name}/status/watch", h.watchApplicationStatus)
	r.Get(base+"/{name}/events", h.getApplicationEvents)
	r.Get(base+"/{name}/current-image", h.getCurrentImage)
	r.Get(base+"/{name}/pods/{pod}/log", h.streamPodLog)
	r.Get(base+"/{name}/pods/{pod}/log/download", h.downloadPodLog)
	r.Get(base+"/{name}/pods/{pod}/log/retention", h.getPodLogRetention)
	r.Put(base+"/{name}/pods/{pod}/restart", h.restartPod)
}

func (h *Handler) mountPipelines(r chi.Router, prefix string) {
	base := prefix + "/namespaces/{namespace}/applications/{name}/pipelines"
	r.Get(base, h.listPipelines)
	r.Get(base+"/{id}", h.getPipeline)
	r.Get(base+"/{id}/steps/watch", h.watchPipelineSteps)
	r.Get(base+"/{id}/log", h.streamPipelineLog)
	r.Put(base+"/{id}/stop", h.stopPipeline)
	r.Put(base+"/{id}/deploy", h.deployPipeline)
	r.Post(base+"/{id}/rollback", h.rollbackPipeline)
	r.Post(base+"/{id}/rollout", h.adjustRollout)
}

func (h *Handler) mountDeployments(r chi.Router, prefix string) {
	base := prefix + "/namespaces/{namespace}/applications/{name}/deployments"
	r.Post(base, h.deployApplication)
	r.Post(base+"/source-upload", h.createBuildSourceUpload)
}

func (h *Handler) mountConfigMaps(r chi.Router, prefix string) {
	base := prefix + "/namespaces/{namespace}/applications/{applicationName}/configmaps"
	r.Get(base, h.getConfigMaps)
	r.Put(base, h.updateConfigMaps)
}

func (h *Handler) mountPodFiles(r chi.Router) {
	base := "/api/namespaces/{namespace}/applications/{name}/pods/{pod}/files"
	r.Get(base, h.listPodFiles)
	r.Get(base+"/download", h.downloadPodFile)
	r.Get(base+"/content", h.getPodFileContent)
	r.Put(base+"/content", h.savePodFileContent)
	r.Post(base+"/upload", h.uploadPodFile)
	r.Delete(base, h.deletePodFile)
	r.Post(base+"/directory", h.createPodDirectory)
	r.Post(base+"/rename", h.renamePodFile)
}

func (h *Handler) mountIDEs(r chi.Router) {
	base := "/api/namespaces/{namespace}/applications/{application}/ides"
	r.Get(base, h.listIDEs)
	r.Post(base, h.createIDE)
	r.Get(base+"/config/default", h.defaultIDEConfig)
	r.Delete(base+"/{name}", h.deleteIDE)
}

func (h *Handler) mountSandbox(r chi.Router, prefix string) {
	base := prefix + "/sandbox"
	r.Get(base+"/images", h.listSandboxImages)
	r.Post(base+"/executions", h.executeSandbox)
	r.Post(base+"/instances", h.createSandboxInstance)
	r.Get(base+"/instances", h.listSandboxInstances)
	r.Get(base+"/instances/{id}", h.getSandboxInstance)
	r.Delete(base+"/instances/{id}", h.deleteSandboxInstance)
	r.Post(base+"/instances/{id}/exec", h.execSandboxInstance)
	r.Get(base+"/instances/{id}/files", h.listSandboxFiles)
	r.Get(base+"/instances/{id}/files/download", h.downloadSandboxFile)
	r.Get(base+"/instances/{id}/files/content", h.getSandboxFileContent)
	r.Put(base+"/instances/{id}/files/content", h.saveSandboxFileContent)
	r.Post(base+"/instances/{id}/files/upload", h.uploadSandboxFile)
	r.Delete(base+"/instances/{id}/files", h.deleteSandboxFile)
	r.Post(base+"/instances/{id}/files/rename", h.renameSandboxFile)
	r.Post(base+"/instances/{id}/files/directory", h.createSandboxDirectory)
}
