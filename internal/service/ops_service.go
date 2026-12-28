package service

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/crypto"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

// --- NodeService ---

type NodeService struct {
	envs    port.EnvironmentRepository
	gateway port.ClusterNodeGateway
}

func NewNodeService(envs port.EnvironmentRepository, gw port.ClusterNodeGateway) *NodeService {
	return &NodeService{envs: envs, gateway: gw}
}

func (s *NodeService) GetNodes(ctx context.Context, envName string) ([]port.NodeStatusView, error) {
	env, err := s.requireEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.gateway.GetNodes(ctx, env)
}

func (s *NodeService) GetNodeMetrics(ctx context.Context, envName string) ([]port.NodeMetricSnapshot, error) {
	env, err := s.requireEnv(ctx, envName)
	if err != nil {
		return nil, err
	}
	return s.gateway.GetNodeMetrics(ctx, env)
}

func (s *NodeService) SetSchedulable(ctx context.Context, envName, nodeName string, schedulable bool) error {
	env, err := s.requireEnv(ctx, envName)
	if err != nil {
		return err
	}
	return s.gateway.SetSchedulable(ctx, env, nodeName, schedulable)
}

func (s *NodeService) requireEnv(ctx context.Context, envName string) (*domain.Environment, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return env, nil
}

// --- ServiceAccountService ---

type ServiceAccountService struct {
	envs    port.EnvironmentRepository
	gateway port.ServiceAccountGateway
}

func NewServiceAccountService(envs port.EnvironmentRepository, gw port.ServiceAccountGateway) *ServiceAccountService {
	return &ServiceAccountService{envs: envs, gateway: gw}
}

func (s *ServiceAccountService) ListServiceAccountNames(ctx context.Context, namespace, envName string) ([]string, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return s.gateway.ListServiceAccountNames(ctx, env, namespace)
}

// --- GitBranchService ---

type GitBranchService struct {
	apps    port.ApplicationRepository
	envs    port.EnvironmentRepository
	gateway port.GitRepositoryGateway
}

func NewGitBranchService(apps port.ApplicationRepository, envs port.EnvironmentRepository, gw port.GitRepositoryGateway) *GitBranchService {
	return &GitBranchService{apps: apps, envs: envs, gateway: gw}
}

func (s *GitBranchService) ListBranches(ctx context.Context, namespace, appName, envName string) ([]port.GitBranchView, error) {
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, bizerr.New("Application not found")
	}
	if app.BuildConfig == nil || app.BuildConfig.SourceType != domain.SourceTypeGit {
		return []port.GitBranchView{}, nil
	}
	repo := app.BuildConfig.Repository()
	if strings.TrimSpace(repo) == "" {
		return []port.GitBranchView{}, nil
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return s.gateway.ListRemoteBranches(ctx, env, repo)
}

// --- PodFileSystemService ---

type PodFileSystemService struct {
	envs    port.EnvironmentRepository
	gateway port.PodFileSystemGateway
	cfg     config.PodFilesystemConfig
}

func NewPodFileSystemService(envs port.EnvironmentRepository, gw port.PodFileSystemGateway, cfg config.PodFilesystemConfig) *PodFileSystemService {
	return &PodFileSystemService{envs: envs, gateway: gw, cfg: cfg}
}

func (s *PodFileSystemService) MaxDownloadSizeBytes() int64 { return s.cfg.MaxDownloadSizeBytes }
func (s *PodFileSystemService) MaxUploadSizeBytes() int64   { return s.cfg.MaxUploadSizeBytes }
func (s *PodFileSystemService) MaxEditSizeBytes() int64     { return s.cfg.MaxEditSizeBytes }

func (s *PodFileSystemService) ResolveEnv(ctx context.Context, envName string) (*domain.Environment, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	return env, nil
}

func (s *PodFileSystemService) ListDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) ([]port.PodFileEntry, error) {
	return s.gateway.ListDirectory(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) GetFileSize(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) (int64, error) {
	return s.gateway.GetFileSize(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) StreamFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, out io.Writer) error {
	return s.gateway.StreamFile(ctx, env, namespace, podName, container, path, out)
}

func (s *PodFileSystemService) UploadFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string, in io.Reader) error {
	return s.gateway.UploadFile(ctx, env, namespace, podName, container, path, in)
}

func (s *PodFileSystemService) DeletePath(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error {
	return s.gateway.DeletePath(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) RenamePath(ctx context.Context, env *domain.Environment, namespace, podName, container, fromPath, toPath string) error {
	return s.gateway.RenamePath(ctx, env, namespace, podName, container, fromPath, toPath)
}

func (s *PodFileSystemService) CreateDirectory(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) error {
	return s.gateway.CreateDirectory(ctx, env, namespace, podName, container, path)
}

func (s *PodFileSystemService) ReadTextFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path string) (string, error) {
	size, err := s.gateway.GetFileSize(ctx, env, namespace, podName, container, path)
	if err != nil {
		return "", err
	}
	if size > s.cfg.MaxEditSizeBytes {
		return "", bizerr.Newf("File too large to edit: %d bytes (max %d KB)", size, s.cfg.MaxEditSizeBytes/1024)
	}
	var buf bytes.Buffer
	if err := s.gateway.StreamFile(ctx, env, namespace, podName, container, path, &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (s *PodFileSystemService) WriteTextFile(ctx context.Context, env *domain.Environment, namespace, podName, container, path, content string) error {
	raw := []byte(content)
	if int64(len(raw)) > s.cfg.MaxEditSizeBytes {
		return bizerr.Newf("Content too large: %d bytes (max %d KB)", len(raw), s.cfg.MaxEditSizeBytes/1024)
	}
	return s.gateway.UploadFile(ctx, env, namespace, podName, container, path, bytes.NewReader(raw))
}

// --- PodMetricHistoryService ---

var historyRangeRe = regexp.MustCompile(`^(\d+)([mh])$`)

type PodMetricHistoryService struct {
	provider port.PodMetricHistoryProvider
	envs     port.EnvironmentRepository
	cfg      config.MetricsHistoryConfig
}

func NewPodMetricHistoryService(provider port.PodMetricHistoryProvider, envs port.EnvironmentRepository, cfg config.MetricsHistoryConfig) *PodMetricHistoryService {
	return &PodMetricHistoryService{provider: provider, envs: envs, cfg: cfg}
}

func (s *PodMetricHistoryService) GetHistory(ctx context.Context, namespace, appName, envName, rangeStr, aggregation string) (*port.PodMetricHistory, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	window, err := s.parseRange(rangeStr)
	if err != nil {
		return nil, err
	}
	mode := parseMetricAggregation(aggregation)
	bucketSec := s.bucketSeconds(window)
	bucketMs := int64(bucketSec) * 1000
	endMs := (time.Now().UnixMilli() / bucketMs) * bucketMs
	startMs := ((endMs - window.Milliseconds()) / bucketMs) * bucketMs

	series, err := s.provider.Query(ctx, env, namespace, appName, startMs, endMs, bucketSec, mode)
	if err != nil {
		return nil, err
	}
	sort.Slice(series, func(i, j int) bool { return series[i].PodName < series[j].PodName })
	return &port.PodMetricHistory{
		IntervalSeconds: bucketSec,
		Aggregation:     strings.ToLower(string(mode)),
		Series:          series,
	}, nil
}

func (s *PodMetricHistoryService) bucketSeconds(window time.Duration) int {
	const maxPoints = 240
	interval := s.cfg.IntervalSeconds
	if interval < 1 {
		interval = 30
	}
	idealSec := int64(window.Seconds()) / maxPoints
	intervalsPerBucket := (idealSec + int64(interval) - 1) / int64(interval)
	if intervalsPerBucket < 2 {
		intervalsPerBucket = 2
	}
	return int(intervalsPerBucket * int64(interval))
}

func (s *PodMetricHistoryService) parseRange(raw string) (time.Duration, error) {
	if strings.TrimSpace(raw) == "" {
		return time.Hour, nil
	}
	m := historyRangeRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(raw)))
	if len(m) != 3 {
		return 0, bizerr.Newf("Unsupported range: %s", raw)
	}
	amount, _ := strconv.ParseInt(m[1], 10, 64)
	if amount <= 0 {
		return 0, bizerr.Newf("Unsupported range: %s", raw)
	}
	var window time.Duration
	if m[2] == "h" {
		window = time.Duration(amount) * time.Hour
	} else {
		window = time.Duration(amount) * time.Minute
	}
	maxHours := s.cfg.MaxRangeHours
	if maxHours <= 0 {
		maxHours = 24
	}
	maxRange := time.Duration(maxHours) * time.Hour
	if window > maxRange {
		return maxRange, nil
	}
	return window, nil
}

func parseMetricAggregation(raw string) domain.MetricAggregation {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "max":
		return domain.MetricAggregationMax
	case "sum":
		return domain.MetricAggregationSum
	default:
		return domain.MetricAggregationAvg
	}
}

// --- ResourceUsageService ---

var usageRangeRe = regexp.MustCompile(`^(\d+)([mhd])$`)

type ResourceUsageService struct {
	envs     port.EnvironmentRepository
	apps     port.ApplicationRepository
	users    *UserService
	provider port.EnvironmentResourceUsageProvider
	nodeGW   port.ClusterNodeGateway
}

func NewResourceUsageService(
	envs port.EnvironmentRepository,
	apps port.ApplicationRepository,
	users *UserService,
	provider port.EnvironmentResourceUsageProvider,
	nodeGW port.ClusterNodeGateway,
) *ResourceUsageService {
	return &ResourceUsageService{
		envs:     envs,
		apps:     apps,
		users:    users,
		provider: provider,
		nodeGW:   nodeGW,
	}
}

func (s *ResourceUsageService) GetEnvironmentUsage(ctx context.Context, envName, rangeStr string) (*port.EnvironmentResourceUsageReport, error) {
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	normalizedRange := strings.ToLower(strings.TrimSpace(rangeStr))
	if normalizedRange == "" {
		normalizedRange = "24h"
	}
	window, err := parseUsageRange(normalizedRange)
	if err != nil {
		return nil, err
	}
	replicaMetrics, err := s.provider.Query(ctx, env, window)
	if err != nil {
		return nil, err
	}
	capacity := s.resolveClusterCapacity(ctx, env)
	apps, err := s.apps.FindByEnvironmentWithRuntimeSpec(ctx, envName)
	if err != nil {
		return nil, err
	}
	ownerSet := make(map[string]struct{})
	for _, a := range apps {
		if strings.TrimSpace(a.Owner) != "" {
			ownerSet[a.Owner] = struct{}{}
		}
	}
	ownerNames, _ := s.users.GetUsernameMapByIDs(ctx, mapKeys(ownerSet))

	type assessedApp struct {
		app        *domain.Application
		ownerName  string
		assessment domain.ResourceUsageAssessment
	}
	assessed := make([]assessedApp, 0, len(apps))
	for _, app := range apps {
		var rtCfg *domain.RuntimeEnvironmentConfig
		if app.RuntimeSpec != nil {
			rtCfg = app.RuntimeSpec.FindEnvironmentConfig(envName)
		}
		alloc := domain.AllocationFromRuntimeSpec(rtCfg)
		replicas := replicaMetrics[port.ApplicationKey{Namespace: app.Namespace, ApplicationName: app.Name}]
		var reported int
		var cpuAvg, cpuPeak, memAvg, memPeak int64
		var hasCPUAvg, hasCPUPeak, hasMemAvg, hasMemPeak bool
		for _, r := range replicas {
			if alloc.Replicas != nil && *alloc.Replicas > 0 && (r.Ordinal < 0 || r.Ordinal >= *alloc.Replicas) {
				continue
			}
			if r.CPUAvgMillis != nil {
				cpuAvg += *r.CPUAvgMillis
				hasCPUAvg = true
			}
			if r.CPUPeakMillis != nil {
				cpuPeak += *r.CPUPeakMillis
				hasCPUPeak = true
			}
			if r.MemAvgBytes != nil {
				memAvg += *r.MemAvgBytes
				hasMemAvg = true
			}
			if r.MemPeakBytes != nil {
				memPeak += *r.MemPeakBytes
				hasMemPeak = true
			}
			if r.HasAnyMetric() {
				reported++
			}
		}
		var cpuAvgPtr, cpuPeakPtr, memAvgPtr, memPeakPtr *int64
		if hasCPUAvg {
			v := cpuAvg
			cpuAvgPtr = &v
		}
		if hasCPUPeak {
			v := cpuPeak
			cpuPeakPtr = &v
		}
		if hasMemAvg {
			v := memAvg
			memAvgPtr = &v
		}
		if hasMemPeak {
			v := memPeak
			memPeakPtr = &v
		}
		assessed = append(assessed, assessedApp{
			app:        app,
			ownerName:  ownerNames[app.Owner],
			assessment: domain.AssessResourceUsage(alloc, reported, cpuAvgPtr, cpuPeakPtr, memAvgPtr, memPeakPtr),
		})
	}
	sort.Slice(assessed, func(i, j int) bool {
		a, b := assessed[i], assessed[j]
		if a.assessment.RankingTier() != b.assessment.RankingTier() {
			return a.assessment.RankingTier() < b.assessment.RankingTier()
		}
		wa, wb := a.assessment.PeakWasteScore(capacity), b.assessment.PeakWasteScore(capacity)
		if wa != wb {
			return wa > wb
		}
		aa, ab := a.assessment.AllocatedScore(capacity), b.assessment.AllocatedScore(capacity)
		if aa != ab {
			return aa > ab
		}
		if a.app.Namespace != b.app.Namespace {
			return a.app.Namespace < b.app.Namespace
		}
		return a.app.Name < b.app.Name
	})

	items := make([]port.ApplicationResourceUsage, 0, len(assessed))
	for _, item := range assessed {
		a := item.assessment
		al := a.Allocation
		items = append(items, port.ApplicationResourceUsage{
			Namespace:                 item.app.Namespace,
			ApplicationName:           item.app.Name,
			Description:               item.app.Description,
			Icon:                      item.app.Icon,
			Owner:                     item.app.Owner,
			OwnerName:                 item.ownerName,
			Replicas:                  al.Replicas,
			ReportedPods:              a.ReportedPods,
			CPUAllocatedMillis:        al.CPUAllocatedMillis,
			CPURequestMillis:          al.CPURequestMillis,
			CPULimitMillis:            al.CPULimitMillis,
			CPUAllocatedFromLimit:     al.CPUAllocatedFromLimit,
			CPUAvgMillis:              a.CPUAvgMillis,
			CPUPeakMillis:             a.CPUPeakMillis,
			CPUAvgUtilizationPercent:  a.CPUAvgUtilizationPct,
			CPUPeakUtilizationPercent: a.CPUPeakUtilizationPct,
			CPUAvgIdleMillis:          a.CPUAvgIdleMillis,
			CPUPeakIdleMillis:         a.CPUPeakIdleMillis,
			MemoryAllocatedBytes:      al.MemoryAllocatedBytes,
			MemoryRequestBytes:        al.MemoryRequestBytes,
			MemoryLimitBytes:          al.MemoryLimitBytes,
			MemoryAllocatedFromLimit:  al.MemoryAllocatedFromLimit,
			MemoryAvgBytes:            a.MemoryAvgBytes,
			MemoryPeakBytes:           a.MemoryPeakBytes,
			MemoryAvgUtilizationPct:   a.MemoryAvgUtilizationPct,
			MemoryPeakUtilizationPct:  a.MemoryPeakUtilizationPct,
			MemoryAvgIdleBytes:        a.MemoryAvgIdleBytes,
			MemoryPeakIdleBytes:       a.MemoryPeakIdleBytes,
		})
	}
	var capCPU, capMem *int64
	if capacity != nil && capacity.IsAvailable() {
		c := capacity.CPUAllocatableMillis
		m := capacity.MemoryAllocatableBytes
		capCPU = &c
		capMem = &m
	}
	return &port.EnvironmentResourceUsageReport{
		Environment:                 envName,
		Range:                       normalizedRange,
		ClusterCPUAllocatableMillis: capCPU,
		ClusterMemoryAllocBytes:     capMem,
		Applications:                items,
	}, nil
}

func (s *ResourceUsageService) resolveClusterCapacity(ctx context.Context, env *domain.Environment) *domain.ClusterResourceCapacity {
	nodes, err := s.nodeGW.GetNodes(ctx, env)
	if err != nil || len(nodes) == 0 {
		return nil
	}
	var cpuTotal, memTotal int64
	for _, n := range nodes {
		if n.CPUAllocatableMillis != nil && *n.CPUAllocatableMillis > 0 {
			cpuTotal += *n.CPUAllocatableMillis
		}
		if n.MemoryAllocatableBytes != nil && *n.MemoryAllocatableBytes > 0 {
			memTotal += *n.MemoryAllocatableBytes
		}
	}
	if cpuTotal <= 0 || memTotal <= 0 {
		return nil
	}
	return &domain.ClusterResourceCapacity{CPUAllocatableMillis: cpuTotal, MemoryAllocatableBytes: memTotal}
}

func parseUsageRange(raw string) (time.Duration, error) {
	m := usageRangeRe.FindStringSubmatch(raw)
	if len(m) != 3 {
		return 0, bizerr.Newf("Unsupported range: %s", raw)
	}
	amount, _ := strconv.ParseInt(m[1], 10, 64)
	if amount <= 0 {
		return 0, bizerr.Newf("Unsupported range: %s", raw)
	}
	var window time.Duration
	switch m[2] {
	case "m":
		window = time.Duration(amount) * time.Minute
	case "h":
		window = time.Duration(amount) * time.Hour
	case "d":
		window = time.Duration(amount) * 24 * time.Hour
	}
	const maxRange = 30 * 24 * time.Hour
	if window > maxRange {
		return maxRange, nil
	}
	return window, nil
}

// --- IdeService ---

type IdeService struct {
	enabled bool
	envs    port.EnvironmentRepository
	apps    port.ApplicationRepository
	gateway port.IdeGateway
}

func NewIdeService(enabled bool, envs port.EnvironmentRepository, apps port.ApplicationRepository, gw port.IdeGateway) *IdeService {
	return &IdeService{enabled: enabled, envs: envs, apps: apps, gateway: gw}
}

func (s *IdeService) IsEnabled() bool { return s.enabled }

func (s *IdeService) GetDefaultConfig(ctx context.Context, envName string) (*port.IdeConfigDto, error) {
	if !s.enabled {
		return nil, bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return nil, err
	}
	return s.gateway.GetDefaultIDEConfig(ctx, env)
}

func (s *IdeService) Create(ctx context.Context, namespace, appName, envName string, cmd port.CreateIdeCommand) (string, error) {
	if !s.enabled {
		return "", bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return "", err
	}
	app, err := s.apps.FindAggregate(ctx, namespace, appName)
	if err != nil {
		return "", err
	}
	if app != nil && app.SourceType() != domain.SourceTypeGit {
		return "", bizerr.New("IDE is only supported for GIT source applications")
	}
	var buildCfg *domain.ApplicationBuildConfig
	if app != nil {
		buildCfg = app.BuildConfig
	}
	return s.gateway.Create(ctx, namespace, appName, env, app, buildCfg, cmd)
}

func (s *IdeService) Delete(ctx context.Context, name, envName string) error {
	if !s.enabled {
		return bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return err
	}
	return s.gateway.Delete(ctx, env, name)
}

func (s *IdeService) List(ctx context.Context, appName, envName string) ([]port.IdeDto, error) {
	if !s.enabled {
		return nil, bizerr.New("IDE feature is disabled")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil || env == nil {
		return []port.IdeDto{}, err
	}
	return s.gateway.List(ctx, env, appName)
}

// --- StaticAssetService ---

type StaticAssetService struct {
	storage port.ObjectStorage
	cfg     config.ObjectStorageConfig
}

func NewStaticAssetService(storage port.ObjectStorage, cfg config.ObjectStorageConfig) *StaticAssetService {
	return &StaticAssetService{storage: storage, cfg: cfg}
}

func (s *StaticAssetService) List(ctx context.Context, path string) ([]port.AssetEntry, error) {
	dirPrefix, err := s.dirPrefix(path)
	if err != nil {
		return nil, err
	}
	listing, err := s.storage.ListDirectory(ctx, dirPrefix)
	if err != nil {
		return nil, err
	}
	entries := make([]port.AssetEntry, 0, len(listing.Folders)+len(listing.Files))
	for _, folder := range listing.Folders {
		entries = append(entries, port.AssetEntry{
			Type: "FOLDER",
			Name: lastSegment(folder),
			Key:  folder,
		})
	}
	for _, f := range listing.Files {
		if f.Key == dirPrefix || strings.HasSuffix(f.Key, "/") {
			continue
		}
		name := lastSegment(f.Key)
		ct := guessContentType(name)
		pubURL := s.storage.BuildPublicURL(f.Key)
		var pubPtr *string
		if pubURL != "" {
			pubPtr = &pubURL
		}
		signedURL, _ := s.storage.CreateDownloadURL(ctx, f.Key)
		var signedPtr *string
		if signedURL != "" {
			signedPtr = &signedURL
		}
		lm := f.LastModified
		entries = append(entries, port.AssetEntry{
			Type:         "FILE",
			Name:         name,
			Key:          f.Key,
			Size:         f.Size,
			LastModified: &lm,
			ContentType:  &ct,
			PublicURL:    pubPtr,
			SignedURL:    signedPtr,
		})
	}
	return entries, nil
}

func (s *StaticAssetService) CreateUploadURL(ctx context.Context, path, fileName, contentType string, fileSize int64) (*port.ObjectStorageUploadResult, error) {
	if strings.TrimSpace(fileName) == "" {
		return nil, bizerr.New("File name is required")
	}
	if fileSize <= 0 {
		return nil, bizerr.New("File size must be greater than 0")
	}
	if s.cfg.MaxFileSizeBytes > 0 && fileSize > s.cfg.MaxFileSizeBytes {
		return nil, bizerr.New("File size exceeds the configured limit")
	}
	dirPrefix, err := s.dirPrefix(path)
	if err != nil {
		return nil, err
	}
	cleanName := strings.TrimLeft(strings.TrimSpace(fileName), "/")
	if cleanName == "" || strings.HasSuffix(cleanName, "/") || strings.Contains(cleanName, "..") {
		return nil, bizerr.New("Invalid file name")
	}
	resolvedCT := normalizeMediaType(mime.TypeByExtension(filepath.Ext(cleanName)))
	if resolvedCT == "" {
		resolvedCT = strings.TrimSpace(contentType)
	}
	if resolvedCT == "" {
		resolvedCT = "application/octet-stream"
	}
	return s.storage.PresignPut(ctx, dirPrefix+cleanName, resolvedCT)
}

func (s *StaticAssetService) Delete(ctx context.Context, key string) error {
	prefix := s.assetPrefix() + "/"
	if strings.TrimSpace(key) == "" || !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") {
		return bizerr.New("Invalid asset key")
	}
	if strings.HasSuffix(key, "/") {
		objs, err := s.storage.ListObjects(ctx, key)
		if err != nil {
			return err
		}
		if len(objs) == 0 {
			return s.storage.DeleteObject(ctx, key)
		}
		keys := make([]string, 0, len(objs))
		for _, o := range objs {
			keys = append(keys, o.Key)
		}
		return s.storage.DeleteObjects(ctx, keys)
	}
	return s.storage.DeleteObject(ctx, key)
}

func (s *StaticAssetService) assetPrefix() string {
	p := strings.Trim(strings.TrimSpace(s.cfg.AssetKeyPrefix), "/")
	if p == "" {
		return "oops-assets"
	}
	return p
}

func (s *StaticAssetService) dirPrefix(raw string) (string, error) {
	trimmed := strings.Trim(strings.TrimSpace(raw), "/")
	if strings.Contains(trimmed, "..") {
		return "", bizerr.New("Invalid path")
	}
	if trimmed == "" {
		return s.assetPrefix() + "/", nil
	}
	return s.assetPrefix() + "/" + trimmed + "/", nil
}

func lastSegment(key string) string {
	stripped := strings.TrimSuffix(key, "/")
	idx := strings.LastIndex(stripped, "/")
	if idx < 0 {
		return stripped
	}
	return stripped[idx+1:]
}

func guessContentType(name string) string {
	if ct := normalizeMediaType(mime.TypeByExtension(filepath.Ext(name))); ct != "" {
		return ct
	}
	return "application/octet-stream"
}

func normalizeMediaType(ct string) string {
	if ct == "" {
		return ""
	}
	mediaType, _, err := mime.ParseMediaType(ct)
	if err != nil || mediaType == "" {
		return ct
	}
	return mediaType
}

// --- SandboxService ---

var sandboxEnvNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type SandboxResourceSpec struct {
	Request string `json:"request"`
	Limit   string `json:"limit"`
}

type SandboxExecutionRequest struct {
	Environment             string               `json:"environment"`
	Image                   string               `json:"image"`
	Commands                []string             `json:"commands"`
	TimeoutSeconds          *int                 `json:"timeoutSeconds"`
	TTLSecondsAfterFinished *int                 `json:"ttlSecondsAfterFinished"`
	CPU                     *SandboxResourceSpec `json:"cpu"`
	Memory                  *SandboxResourceSpec `json:"memory"`
	Env                     map[string]string    `json:"env"`
}

type SandboxInstanceCreateRequest struct {
	Environment         string               `json:"environment"`
	Image               string               `json:"image"`
	Name                string               `json:"name"`
	CPU                 *SandboxResourceSpec `json:"cpu"`
	Memory              *SandboxResourceSpec `json:"memory"`
	Env                 map[string]string    `json:"env"`
	UseDefaultKeepalive *bool                `json:"useDefaultKeepalive"`
}

type SandboxInstanceExecRequest struct {
	Command        string `json:"command"`
	TimeoutSeconds *int   `json:"timeoutSeconds"`
}

type SandboxTerminalTarget struct {
	Environment *domain.Environment
	Namespace   string
	PodName     string
}

type SandboxService struct {
	envs    port.EnvironmentRepository
	gateway port.SandboxExecutionGateway
	users   *UserService
	cfg     config.SandboxConfig
}

func NewSandboxService(envs port.EnvironmentRepository, gw port.SandboxExecutionGateway, users *UserService, cfg config.SandboxConfig) *SandboxService {
	return &SandboxService{envs: envs, gateway: gw, users: users, cfg: cfg}
}

func (s *SandboxService) ListRuntimes() []string {
	out := make([]string, 0, len(s.cfg.Images)+2)
	for _, b := range domain.BuiltinSandboxRuntimes() {
		out = append(out, b.Key)
	}
	out = append(out, s.cfg.Images...)
	sort.Strings(out)
	return out
}

func (s *SandboxService) Execute(ctx context.Context, req SandboxExecutionRequest, callerUserID string) (*port.SandboxExecutionResult, error) {
	env, spec, err := s.prepareExecution(ctx, req, callerUserID)
	if err != nil {
		return nil, err
	}
	return s.gateway.Execute(ctx, env, spec)
}

func (s *SandboxService) StreamExecution(ctx context.Context, req SandboxExecutionRequest, callerUserID string, sink port.EventStreamSink) error {
	env, spec, err := s.prepareExecution(ctx, req, callerUserID)
	if err != nil {
		return err
	}
	return s.gateway.Stream(ctx, env, spec, sink)
}

func (s *SandboxService) prepareExecution(ctx context.Context, req SandboxExecutionRequest, callerUserID string) (*domain.Environment, port.SandboxJobSpec, error) {
	envName := strings.TrimSpace(req.Environment)
	image := strings.TrimSpace(req.Image)
	if envName == "" {
		return nil, port.SandboxJobSpec{}, bizerr.New("environment is required")
	}
	if image == "" {
		return nil, port.SandboxJobSpec{}, bizerr.New("image is required")
	}
	if len(req.Commands) == 0 {
		return nil, port.SandboxJobSpec{}, bizerr.New("commands is required and must contain at least one command")
	}
	trimmed := make([]string, 0, len(req.Commands))
	for _, c := range req.Commands {
		if t := strings.TrimSpace(c); t != "" {
			trimmed = append(trimmed, t)
		}
	}
	if len(trimmed) == 0 {
		return nil, port.SandboxJobSpec{}, bizerr.New("commands must contain at least one non-blank command")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, port.SandboxJobSpec{}, err
	}
	if env == nil {
		return nil, port.SandboxJobSpec{}, bizerr.Newf("Environment not found: %s", envName)
	}
	timeout, err := positiveOrDefault(req.TimeoutSeconds, 300, "timeoutSeconds")
	if err != nil {
		return nil, port.SandboxJobSpec{}, err
	}
	ttl, err := nonNegativeOrDefault(req.TTLSecondsAfterFinished, 60, "ttlSecondsAfterFinished")
	if err != nil {
		return nil, port.SandboxJobSpec{}, err
	}
	sanitizedEnv, err := sanitizeSandboxEnv(req.Env)
	if err != nil {
		return nil, port.SandboxJobSpec{}, err
	}
	cpuReq, cpuLim := "100m", "1"
	if req.CPU != nil {
		if t := strings.TrimSpace(req.CPU.Request); t != "" {
			cpuReq = t
		}
		if t := strings.TrimSpace(req.CPU.Limit); t != "" {
			cpuLim = t
		}
	}
	memReq, memLim := "128Mi", "512Mi"
	if req.Memory != nil {
		if t := strings.TrimSpace(req.Memory.Request); t != "" {
			memReq = t
		}
		if t := strings.TrimSpace(req.Memory.Limit); t != "" {
			memLim = t
		}
	}
	return env, port.SandboxJobSpec{
		Image:                   image,
		Command:                 strings.Join(trimmed, "\n"),
		TimeoutSeconds:          timeout,
		TTLSecondsAfterFinished: ttl,
		CPURequest:              cpuReq,
		CPULimit:                cpuLim,
		MemoryRequest:           memReq,
		MemoryLimit:             memLim,
		Env:                     sanitizedEnv,
		CreatedByUserID:         callerUserID,
	}, nil
}

func (s *SandboxService) CreateInstance(ctx context.Context, req SandboxInstanceCreateRequest, callerUserID string) (*domain.SandboxInstance, error) {
	envName := strings.TrimSpace(req.Environment)
	image := strings.TrimSpace(req.Image)
	if envName == "" {
		return nil, bizerr.New("environment is required")
	}
	if image == "" {
		return nil, bizerr.New("image is required")
	}
	env, err := s.envs.FindByName(ctx, envName)
	if err != nil {
		return nil, err
	}
	if env == nil {
		return nil, bizerr.Newf("Environment not found: %s", envName)
	}
	if strings.TrimSpace(env.WorkNamespace) == "" {
		return nil, bizerr.Newf("Environment has no work namespace configured: %s", envName)
	}
	sandboxID := crypto.NewNanoID()
	name := strings.TrimSpace(req.Name)
	resolvedName := name
	if resolvedName == "" {
		resolvedName = sandboxID
	} else {
		existing, err := s.gateway.ListPersistent(ctx, env, callerUserID, "")
		if err != nil {
			return nil, err
		}
		for _, item := range existing {
			if item.Name == resolvedName {
				return nil, bizerr.Newf("Sandbox name already exists: %s", resolvedName)
			}
		}
	}
	sanitizedEnv, err := sanitizeSandboxEnv(req.Env)
	if err != nil {
		return nil, err
	}
	var cpuReq, cpuLim, memReq, memLim string
	if req.CPU != nil {
		cpuReq = strings.TrimSpace(req.CPU.Request)
		cpuLim = strings.TrimSpace(req.CPU.Limit)
	}
	if req.Memory != nil {
		memReq = strings.TrimSpace(req.Memory.Request)
		memLim = strings.TrimSpace(req.Memory.Limit)
	}
	keepalive := req.UseDefaultKeepalive == nil || *req.UseDefaultKeepalive
	return s.gateway.CreatePersistent(ctx, env, port.PersistentSandboxSpec{
		SandboxID:           sandboxID,
		Name:                resolvedName,
		Image:               image,
		CPURequest:          cpuReq,
		CPULimit:            cpuLim,
		MemoryRequest:       memReq,
		MemoryLimit:         memLim,
		Env:                 sanitizedEnv,
		CreatedByUserID:     callerUserID,
		UseDefaultKeepalive: keepalive,
	})
}

func (s *SandboxService) ListInstances(ctx context.Context, envName, image string) ([]domain.SandboxInstance, error) {
	resolvedEnv := strings.TrimSpace(envName)
	resolvedImg := strings.TrimSpace(image)
	var items []domain.SandboxInstance
	if resolvedEnv != "" {
		env, err := s.envs.FindByName(ctx, resolvedEnv)
		if err != nil {
			return nil, err
		}
		if env == nil {
			return nil, bizerr.Newf("Environment not found: %s", resolvedEnv)
		}
		if strings.TrimSpace(env.WorkNamespace) == "" {
			return []domain.SandboxInstance{}, nil
		}
		items, err = s.gateway.ListPersistent(ctx, env, "", resolvedImg)
		if err != nil {
			return nil, err
		}
	} else {
		envs, err := s.envs.FindAll(ctx)
		if err != nil {
			return nil, err
		}
		for _, env := range envs {
			if strings.TrimSpace(env.WorkNamespace) == "" {
				continue
			}
			part, err := s.gateway.ListPersistent(ctx, env, "", resolvedImg)
			if err != nil {
				slog.Warn("Failed to list persistent sandboxes for environment", "env", env.Name, "error", err)
				continue
			}
			items = append(items, part...)
		}
	}
	return s.resolveCreatorNames(ctx, items), nil
}

func (s *SandboxService) GetInstance(ctx context.Context, sandboxID string) (*domain.SandboxInstance, error) {
	_, inst, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return nil, err
	}
	resolved := s.resolveCreatorNames(ctx, []domain.SandboxInstance{*inst})
	return &resolved[0], nil
}

func (s *SandboxService) DeleteInstance(ctx context.Context, sandboxID string) error {
	env, _, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return err
	}
	return s.gateway.DeletePersistent(ctx, env, sandboxID)
}

func (s *SandboxService) ExecInstance(ctx context.Context, sandboxID string, req SandboxInstanceExecRequest) (*port.SandboxExecutionResult, error) {
	env, cmd, timeout, err := s.prepareInstanceExec(ctx, sandboxID, req)
	if err != nil {
		return nil, err
	}
	return s.gateway.ExecInstance(ctx, env, sandboxID, cmd, timeout)
}

func (s *SandboxService) StreamExecInstance(ctx context.Context, sandboxID string, req SandboxInstanceExecRequest, sink port.EventStreamSink) error {
	env, cmd, timeout, err := s.prepareInstanceExec(ctx, sandboxID, req)
	if err != nil {
		return err
	}
	return s.gateway.StreamExecInstance(ctx, env, sandboxID, cmd, timeout, sink)
}

func (s *SandboxService) ResolveTerminalTarget(ctx context.Context, sandboxID string) (*SandboxTerminalTarget, error) {
	env, inst, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return nil, err
	}
	if inst.Status != domain.SandboxStatusRunning {
		return nil, bizerr.Newf("Sandbox is not running: %s", inst.Status)
	}
	return &SandboxTerminalTarget{
		Environment: env,
		Namespace:   env.WorkNamespace,
		PodName:     "oops-sandbox-" + sandboxID + "-0",
	}, nil
}

func (s *SandboxService) prepareInstanceExec(ctx context.Context, sandboxID string, req SandboxInstanceExecRequest) (*domain.Environment, string, int, error) {
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" {
		return nil, "", 0, bizerr.New("command is required")
	}
	env, inst, err := s.findInstance(ctx, sandboxID)
	if err != nil {
		return nil, "", 0, err
	}
	if inst.Status != domain.SandboxStatusRunning {
		return nil, "", 0, bizerr.Newf("Sandbox is not running: %s", inst.Status)
	}
	timeout, err := positiveOrDefault(req.TimeoutSeconds, 300, "timeoutSeconds")
	if err != nil {
		return nil, "", 0, err
	}
	return env, cmd, timeout, nil
}

func (s *SandboxService) findInstance(ctx context.Context, sandboxID string) (*domain.Environment, *domain.SandboxInstance, error) {
	if strings.TrimSpace(sandboxID) == "" {
		return nil, nil, bizerr.New("Sandbox id is required")
	}
	envs, err := s.envs.FindAll(ctx)
	if err != nil {
		return nil, nil, err
	}
	for _, env := range envs {
		if strings.TrimSpace(env.WorkNamespace) == "" {
			continue
		}
		inst, err := s.gateway.FindPersistent(ctx, env, sandboxID)
		if err != nil || inst == nil {
			continue
		}
		return env, inst, nil
	}
	return nil, nil, bizerr.Newf("Sandbox not found: %s", sandboxID)
}

func (s *SandboxService) resolveCreatorNames(ctx context.Context, items []domain.SandboxInstance) []domain.SandboxInstance {
	if len(items) == 0 {
		return []domain.SandboxInstance{}
	}
	idSet := make(map[string]struct{})
	for _, item := range items {
		if strings.TrimSpace(item.CreatedBy) != "" {
			idSet[item.CreatedBy] = struct{}{}
		}
	}
	names, _ := s.users.GetUsernameMapByIDs(ctx, mapKeys(idSet))
	for i := range items {
		if n, ok := names[items[i].CreatedBy]; ok {
			items[i].CreatedByName = n
		}
	}
	return items
}

func positiveOrDefault(v *int, fallback int, field string) (int, error) {
	if v == nil {
		return fallback, nil
	}
	if *v <= 0 {
		return 0, bizerr.Newf("%s must be positive", field)
	}
	return *v, nil
}

func nonNegativeOrDefault(v *int, fallback int, field string) (int, error) {
	if v == nil {
		return fallback, nil
	}
	if *v < 0 {
		return 0, bizerr.Newf("%s must be non-negative", field)
	}
	return *v, nil
}

func sanitizeSandboxEnv(env map[string]string) (map[string]string, error) {
	if len(env) == 0 {
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(env))
	for k, v := range env {
		name := strings.TrimSpace(k)
		if name == "" {
			continue
		}
		if !sandboxEnvNameRe.MatchString(name) {
			return nil, bizerr.Newf("Invalid env var name: %s (must match [A-Za-z_][A-Za-z0-9_]*)", name)
		}
		out[name] = v
	}
	return out, nil
}
