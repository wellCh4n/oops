package service

import (
	"context"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wellch4n/oops/internal/bizerr"
	"github.com/wellch4n/oops/internal/config"
	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

var (
	historyRangeRe = regexp.MustCompile(`^(\d+)([mh])$`)
	usageRangeRe   = regexp.MustCompile(`^(\d+)([mhd])$`)
)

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
