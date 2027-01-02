package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/feishu"
	"github.com/wellch4n/oops/internal/gitclient"
	"github.com/wellch4n/oops/internal/kubernetes"
	"github.com/wellch4n/oops/internal/metrics"
	"github.com/wellch4n/oops/internal/registry"
	"github.com/wellch4n/oops/internal/scheduler"
	"github.com/wellch4n/oops/internal/service"
	"github.com/wellch4n/oops/internal/storage"
	"github.com/wellch4n/oops/internal/store"
	"github.com/wellch4n/oops/internal/transport/httpapi"
	mcpserver "github.com/wellch4n/oops/internal/transport/mcp"
)

func main() {
	if err := run(); err != nil {
		slog.Error("oops server exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		configPathFlag string
		portFlag       int
	)
	flag.StringVar(&configPathFlag, "config", "", "Path to config file (config.toml or legacy application.yml)")
	flag.IntVar(&portFlag, "port", 0, "HTTP server listen port (overrides config)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	resolvedConfigPath := config.ResolvePath(configPathFlag)
	cfg, err := config.Load(resolvedConfigPath)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	handlerOpts := &slog.HandlerOptions{Level: cfg.Logging.SlogLevel()}
	if cfg.Logging.ResolvedFormat() == "json" {
		slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, handlerOpts)))
	} else {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stdout, handlerOpts)))
	}
	if portFlag > 0 {
		cfg.Server.Port = portFlag
	}
	if err := cfg.ValidatePipelineCache(); err != nil {
		return err
	}
	if config.IsLegacyYAMLPath(resolvedConfigPath) {
		slog.Warn("Loaded legacy YAML configuration; please migrate to config.toml",
			"config", resolvedConfigPath,
		)
	}
	slog.Info("Loaded OOPS configuration",
		"config", resolvedConfigPath,
		"port", cfg.Server.Port,
		"logLevel", cfg.Logging.SlogLevel().String(),
		"logFormat", cfg.Logging.ResolvedFormat(),
	)

	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	// Database: timezone handling lives strictly in the MySQL driver config (parseTime=true, loc=...).
	if err := store.Migrate(ctx, cfg); err != nil {
		return fmt.Errorf("run database migrations: %w", err)
	}
	db, err := store.Open(ctx, cfg)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()

	lockRegistry, err := store.NewMysqlNamedLockRegistry(cfg)
	if err != nil {
		return fmt.Errorf("init mysql named lock registry: %w", err)
	}
	defer func() { _ = lockRegistry.Close() }()

	// Crypto & JWT
	cipher, err := crypto.NewCipher(cfg.Crypto.SecretKey)
	if err != nil {
		return fmt.Errorf("init crypto cipher: %w", err)
	}
	jwtManager, err := crypto.NewJWTManager(cfg.JWT.Secret, cfg.JWTExpiration())
	if err != nil {
		return fmt.Errorf("init jwt manager: %w", err)
	}

	// Repositories
	userRepo := store.NewUserRepository(db)
	extAccountRepo := store.NewExternalAccountRepository(db)
	namespaceRepo := store.NewNamespaceRepository(db)
	envRepo := store.NewEnvironmentRepository(db, cipher)
	domainRepo := store.NewDomainRepository(db, cipher)
	appRepo := store.NewApplicationRepository(db)
	pipelineRepo := store.NewPipelineRepository(db)
	alertStateRepo := store.NewAlertStateRepository(db)

	// External infrastructure adapters
	objStorage := storage.NewS3ObjectStorage(cfg.ObjectStorage)
	gitGW := gitclient.NewGoGitRepositoryGateway()
	registryValidator := registry.NewValidator()

	promTransport := metrics.NewAPIServerProxyPrometheusTransport()
	metricHistoryProvider := metrics.NewPrometheusPodMetricHistoryProvider(promTransport, cfg.Metrics.History)
	resourceUsageProvider := metrics.NewPrometheusEnvironmentResourceUsageProvider(promTransport, cfg.Metrics.History)
	resourceAlertProbe := metrics.NewPrometheusResourceAlertProbe(promTransport, cfg.Metrics.History)

	// Kubernetes client-go pool, gateways, and informers
	k8sPool := kubernetes.NewClientPool()
	defer func() { _ = k8sPool.Close() }()

	k8sGW := kubernetes.NewGateway(k8sPool, *cfg, objStorage, registryValidator.IsValid)
	defer func() { _ = k8sGW.Close() }()
	k8sGW.Informers.SetLockRegistry(lockRegistry)

	sandboxGW := kubernetes.NewSandboxGateway(k8sGW)

	// External auth & messaging (Feishu)
	feishuAuth := feishu.NewAuthStrategy(cfg.Feishu, extAccountRepo, userRepo, jwtManager)
	feishuMsg := feishu.NewMessageStrategy(cfg.Feishu, extAccountRepo)

	// Core services
	userService := service.NewUserService(userRepo)
	if err := userService.EnsureDefaultAdmin(ctx, cfg.Admin.Password); err != nil {
		return fmt.Errorf("ensure default admin: %w", err)
	}

	extAccountService := service.NewExternalAccountService(feishuAuth)
	extMessageService := service.NewExternalMessageService(feishuMsg)
	notifier := service.NewNotifier(extMessageService, userService)
	notifier.SetOnEnvironmentChanged(func(envName string) {
		if envName != "" {
			k8sGW.InvalidateEnvironment(envName)
		}
		go func() {
			if envs, err := envRepo.FindAll(ctx); err == nil {
				k8sGW.Informers.Reconcile(envs)
			}
		}()
	})

	namespaceService := service.NewNamespaceService(namespaceRepo)
	envService := service.NewEnvironmentService(envRepo, k8sGW, pipelineRepo, notifier)
	domainService := service.NewDomainService(domainRepo, envRepo, appRepo)
	featureService := service.NewFeatureService(cfg)

	appService := service.NewApplicationService(
		appRepo, envRepo, domainRepo, pipelineRepo, userService,
		k8sGW, k8sGW, k8sGW, k8sGW,
	)
	configMapService := service.NewConfigMapService(envRepo, k8sGW)
	namespaceMigrationService := service.NewNamespaceMigrationService(
		appRepo, pipelineRepo, envRepo, namespaceRepo, domainRepo, userService,
		k8sGW, k8sGW, k8sGW,
	)
	indexService := service.NewIndexService(appRepo, pipelineRepo)

	deployRunner := service.NewArtifactDeployRunner(pipelineRepo, envRepo, domainRepo, k8sGW, k8sGW, notifier)
	deploymentService := service.NewDeploymentService(appRepo, pipelineRepo, envRepo, userService, k8sGW, k8sGW, deployRunner, notifier)
	pipelineService := service.NewPipelineService(pipelineRepo, appRepo, envRepo, userService, deployRunner, k8sGW, k8sGW, k8sGW, notifier)

	nodeService := service.NewNodeService(envRepo, k8sGW)
	saService := service.NewServiceAccountService(envRepo, k8sGW)
	gitBranchService := service.NewGitBranchService(appRepo, envRepo, gitGW)
	podFSService := service.NewPodFileSystemService(envRepo, k8sGW, cfg.PodFilesystem)
	metricHistoryService := service.NewPodMetricHistoryService(metricHistoryProvider, envRepo, cfg.Metrics.History)
	resourceUsageService := service.NewResourceUsageService(envRepo, appRepo, userService, resourceUsageProvider, k8sGW)
	ideService := service.NewIDEService(cfg.IDE.Enabled, envRepo, appRepo, k8sGW)
	staticAssetService := service.NewStaticAssetService(objStorage, cfg.ObjectStorage)
	sandboxService := service.NewSandboxService(envRepo, sandboxGW, userService, cfg.Sandbox)

	// Wire K8s informer live StatefulSet reverse-sync -> DB
	k8sGW.SetOnStatefulSetSync(func(syncCtx context.Context, syncEvent kubernetes.StatefulSetSync) error {
		if syncEvent.Runtime != nil {
			_, err := appService.SyncRuntimeSpecFromRuntime(syncCtx, service.RuntimeSpecChangedEvent{
				Environment:     syncEvent.Environment,
				Namespace:       syncEvent.Namespace,
				ApplicationName: syncEvent.ApplicationName,
				Replicas:        syncEvent.Runtime.Replicas,
				CPURequest:      syncEvent.Runtime.CPURequest,
				CPULimit:        syncEvent.Runtime.CPULimit,
				MemoryRequest:   syncEvent.Runtime.MemoryRequest,
				MemoryLimit:     syncEvent.Runtime.MemoryLimit,
			})
			if err != nil {
				slog.Warn("Failed to sync runtime spec from K8s", "app", syncEvent.ApplicationName, "error", err)
			}
		}
		if syncEvent.Expert != nil {
			_, err := appService.SyncExpertConfigFromRuntime(syncCtx, service.ExpertConfigChangedEvent{
				Environment:        syncEvent.Environment,
				Namespace:          syncEvent.Namespace,
				ApplicationName:    syncEvent.ApplicationName,
				ServiceAccountName: syncEvent.Expert.ServiceAccountName,
				PriorityManaged:    syncEvent.Expert.PriorityManaged,
				Priority:           syncEvent.Expert.Priority,
				NodeNamesManaged:   syncEvent.Expert.NodeNamesManaged,
				NodeNames:          syncEvent.Expert.NodeNames,
			})
			if err != nil {
				slog.Warn("Failed to sync expert config from K8s", "app", syncEvent.ApplicationName, "error", err)
			}
		}
		return nil
	})

	// Warm up environment informers asynchronously and reconcile every 30s so multi-server
	// environment changes or transient boot DB errors converge automatically.
	go func() {
		reconcile := func() {
			rCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			envs, err := envRepo.FindAll(rCtx)
			if err != nil {
				slog.Warn("Failed to list environments for informer reconcile", "error", err)
				return
			}
			k8sGW.Informers.Reconcile(envs)
		}
		reconcile()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				reconcile()
			}
		}
	}()

	// Start background schedulers
	pipelineScanJob := scheduler.NewPipelineScanJob(
		appRepo, pipelineRepo, envRepo, k8sGW, k8sGW, deployRunner, lockRegistry, notifier,
	)
	pipelineScanJob.Start(ctx)

	scheduledRestartJob := scheduler.NewScheduledRestartJob(
		appRepo, envRepo, pipelineRepo, k8sGW, lockRegistry,
	)
	scheduledRestartJob.Start(ctx)

	resourceAlertJob := scheduler.NewResourceAlertScanJob(
		appRepo, envRepo, alertStateRepo, resourceAlertProbe, cfg.Metrics.Alert, lockRegistry, notifier,
	)
	resourceAlertJob.Start(ctx)

	// Start optional inbound Feishu event long connection (opt-in)
	feishuEvents := feishu.NewEventClient(cfg.Feishu, func(ev domain.ExternalUserDeactivatedEvent) {
		evCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		service.HandleExternalUserDeactivated(evCtx, ev, extAccountRepo, userService)
	})
	feishuEvents.Start(ctx)

	// MCP Server (official Go SDK, mounted at /mcp behind OpenAPI auth)
	mcpHandler := mcpserver.NewHandler(mcpserver.Deps{
		Namespaces:    namespaceService,
		Environments:  envService,
		Domains:       domainService,
		Applications:  appService,
		ConfigMaps:    configMapService,
		Deployments:   deploymentService,
		Pipelines:     pipelineService,
		ObjectStorage: objStorage,
		AgentPrompt:   cfg.Agent.Prompt,
		UserIDFromContext: func(c context.Context) (string, bool) {
			p, ok := httpapi.PrincipalFromContext(c)
			return p.UserID, ok
		},
	})

	router := httpapi.NewRouter(httpapi.Deps{
		Config:              cfg,
		JWT:                 jwtManager,
		Users:               userService,
		ExternalAccounts:    extAccountService,
		Namespaces:          namespaceService,
		Environments:        envService,
		Domains:             domainService,
		Features:            featureService,
		Applications:        appService,
		Deployments:         deploymentService,
		Pipelines:           pipelineService,
		ConfigMaps:          configMapService,
		NamespaceMigrations: namespaceMigrationService,
		Indexes:             indexService,
		GitBranches:         gitBranchService,
		PodFiles:            podFSService,
		MetricHistory:       metricHistoryService,
		Nodes:               nodeService,
		ServiceAccounts:     saService,
		ResourceUsage:       resourceUsageService,
		IDEs:                ideService,
		Assets:              staticAssetService,
		Sandboxes:           sandboxService,
		ObjectStorage:       objStorage,
		Terminals:           k8sGW,
		MCPHandler:          mcpHandler,
		ShutdownCtx:         ctx,
	})

	addr := fmt.Sprintf(":%d", cfg.Server.Port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           router,
		ReadHeaderTimeout: 30 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("OOPS Go backend listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		slog.Info("Shutting down OOPS server gracefully")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}
