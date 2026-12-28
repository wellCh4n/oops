package kubernetes

import (
	"strconv"
	"testing"
	"time"

	apps "k8s.io/api/apps/v1"
	"k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	meta "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/wellch4n/oops/internal/domain"
	"github.com/wellch4n/oops/internal/port"
)

func testSet() *apps.StatefulSet {
	s := &apps.StatefulSet{ObjectMeta: metadata("team", "shop")}
	s.Labels = appLabels(s.Name)
	s.UID = "uid"
	s.Generation = 2
	s.Spec.Replicas = ptr(int32(3))
	s.Spec.Template.Spec.Containers = []v1.Container{{Name: "sidecar", Image: "side:v1"}, {Name: "shop", Image: "img:v2"}}
	s.Status = apps.StatefulSetStatus{
		ObservedGeneration: 2,
		CurrentRevision:    "v1",
		UpdateRevision:     "v2",
		ReadyReplicas:      2,
		UpdatedReplicas:    1,
	}
	return s
}

func testPod(i int, revision string, running bool) *v1.Pod {
	p := &v1.Pod{ObjectMeta: metadata("team", "shop-"+strconv.Itoa(i))}
	p.Labels = appLabels("shop")
	p.Labels[revisionLabel] = revision
	p.Status.Phase = v1.PodRunning
	if running {
		p.Status.Conditions = []v1.PodCondition{{Type: v1.PodReady, Status: v1.ConditionTrue}}
	} else {
		p.Status.ContainerStatuses = []v1.ContainerStatus{{Name: "shop", State: v1.ContainerState{Waiting: &v1.ContainerStateWaiting{Reason: "CrashLoopBackOff"}}}}
	}
	return p
}

func TestRolloutHealth(t *testing.T) {
	s := testSet()
	p := testPod(2, "v2", false)
	g, env, c := setup(t, s, testPod(0, "v1", true), testPod(1, "v1", true), p)
	ctx := t.Context()
	health := func(r *domain.RolloutState) *port.DeploymentHealth {
		t.Helper()
		h, e := g.GetDeploymentHealth(ctx, env, "team", "shop", "p", r)
		check(t, e)
		return h
	}
	update := func() {
		t.Helper()
		_, e := c.Kube.AppsV1().StatefulSets("team").UpdateStatus(ctx, s, meta.UpdateOptions{})
		check(t, e)
	}
	equal(t, health(nil).FailureReason, "CrashLoopBackOff (shop-2)")
	s.Status.ObservedGeneration = 1
	update()
	equal(t, health(nil).HasFailure(), false)
	s.Status.ObservedGeneration = 2
	s.Status.UpdateRevision = "v3"
	update()
	equal(t, health(nil).HasFailure(), false)
	s.Status.UpdateRevision = "v2"
	s.Status.ReadyReplicas = 3
	s.Status.UpdatedReplicas = 3
	update()
	equal(t, health(nil).RolloutComplete(), true)
	s.Status.UpdatedReplicas = 1
	update()
	_, e := c.Kube.CoreV1().Pods("team").UpdateStatus(ctx, testPod(2, "v2", true), meta.UpdateOptions{})
	check(t, e)
	r := &domain.RolloutState{TargetReplicas: 1, TotalReplicas: 3, PreviousRevision: "v1", PreviousArtifact: "img:v1"}
	equal(t, health(r).Progress, domain.RolloutProgressStepConverged)
	r.TargetReplicas = 2
	equal(t, health(r).Progress, domain.RolloutProgressInProgress)
	s.Status.CurrentRevision = "v2"
	s.Status.UpdatedReplicas = 3
	update()
	equal(t, health(r).Progress, domain.RolloutProgressNoChange)
	baseline, e := g.GetWorkloadBaseline(ctx, env, "team", "shop")
	check(t, e)
	equal(t, baseline.IsReadyForCanary(3), true)
	equal(t, baseline.CurrentArtifact, "img:v2")
	check(t, g.DeleteWorkload(ctx, env, "team", "shop"))
	equal(t, health(nil).WorkloadMissing, true)
}

func TestRolloutStepAndAbort(t *testing.T) {
	for _, tc := range []string{"owned", "foreign", "pruned"} {
		t.Run(tc, func(t *testing.T) {
			s := testSet()
			setPartition(s, 2)
			g, env, c := setup(t, s, testPod(0, "v1", false), testPod(1, "v2", false), testPod(2, "v2", true))
			ctx := t.Context()
			if tc != "pruned" {
				rev := &apps.ControllerRevision{
					ObjectMeta: metadata("team", "v1"),
					Data:       runtime.RawExtension{Raw: []byte(`{"spec":{"template":{"$patch":"replace","spec":{"serviceAccountName":"old-sa","containers":[{"name":"shop","image":"img:v1"}]}}}}`)},
				}
				rev.OwnerReferences = owner(s)
				if tc == "foreign" {
					rev.OwnerReferences[0].UID = "different"
				}
				_, e := c.Kube.AppsV1().ControllerRevisions("team").Create(ctx, rev, meta.CreateOptions{})
				check(t, e)
			}
			r := &domain.RolloutState{TargetReplicas: 2, TotalReplicas: 3, PreviousRevision: "v1", PreviousArtifact: "img:v1"}
			check(t, g.ApplyRolloutStep(ctx, env, "team", "shop", "p", r))
			live, e := workload(ctx, c, "team", "shop")
			check(t, e)
			equal(t, getPartition(live), 1)
			pods, e := c.Kube.CoreV1().Pods("team").List(ctx, meta.ListOptions{})
			check(t, e)
			equal(t, len(pods.Items), 2)
			_, e = c.Kube.CoreV1().Pods("team").Get(ctx, "shop-0", meta.GetOptions{})
			check(t, e)
			r.TargetReplicas = 0
			check(t, g.ApplyRolloutStep(ctx, env, "team", "shop", "p", r))
			live, e = workload(ctx, c, "team", "shop")
			check(t, e)
			equal(t, getPartition(live), 0)
			equal(t, containerImage(live), "img:v1")
			equal(t, live.Spec.Template.Spec.ServiceAccountName == "old-sa", tc == "owned")
			live.Status.CurrentRevision = "v1"
			live.Status.UpdateRevision = "v1"
			live.Status.UpdatedReplicas = 3
			live.Status.ReadyReplicas = 3
			_, e = c.Kube.AppsV1().StatefulSets("team").UpdateStatus(ctx, live, meta.UpdateOptions{})
			check(t, e)
			h, e := g.GetDeploymentHealth(ctx, env, "team", "shop", "p", r)
			check(t, e)
			equal(t, h.RolloutComplete(), true)
		})
	}
}

func TestRuntimeAndExpert(t *testing.T) {
	s := testSet()
	setPartition(s, 2)
	applicationContainer(s).Resources.Requests = v1.ResourceList{v1.ResourceEphemeralStorage: resource.MustParse("1Gi")}
	g, env, c := setup(t, s, testPod(0, "v1", false))
	ctx := t.Context()
	spec := &domain.RuntimeEnvironmentConfig{Replicas: ptr(4)}
	check(t, g.ApplyRuntimeSpec(ctx, env, "team", "shop", spec))
	_, e := c.Kube.CoreV1().Pods("team").Get(ctx, "shop-0", meta.GetOptions{})
	check(t, e)
	spec.CPURequest = "500m"
	spec.MemoryRequest = "512"
	spec.MemoryLimit = "1Gi"
	check(t, g.ApplyRuntimeSpec(ctx, env, "team", "shop", spec))
	_, e = c.Kube.CoreV1().Pods("team").Get(ctx, "shop-0", meta.GetOptions{})
	equal(t, apierrors.IsNotFound(e), true)
	live, e := workload(ctx, c, "team", "shop")
	check(t, e)
	equal(t, getPartition(live), 0)
	equal(t, live.Spec.Template.Spec.Containers[0].Image, "side:v1")
	equal(t, len(applicationContainer(live).Resources.Requests), 3)
	r := RuntimeSpecFromStatefulSet("prod", live)
	equal(t, *r.Replicas, 4)
	equal(t, r.CPURequest, "0.5")
	equal(t, r.MemoryLimit, "1024")
	equal(t, r.MemoryRequest, "512")
	check(t, g.ApplyExpertConfig(ctx, env, "team", "shop", &domain.ExpertEnvironmentConfig{Priority: "LOW", NodeNames: []string{"node"}}))
	check(t, g.RolloutRestart(ctx, env, "team", "shop"))
	live, e = workload(ctx, c, "team", "shop")
	check(t, e)
	ts, e := time.Parse(time.RFC3339, live.Spec.Template.Annotations["kubectl.kubernetes.io/restartedAt"])
	check(t, e)
	equal(t, ts.Second(), 0)
	x := ExpertConfigFromStatefulSet("prod", live)
	equal(t, x.ServiceAccountName, "")
	equal(t, x.Priority, "LOW")
	equal(t, x.NodeNames[0], "node")
	pod := &live.Spec.Template.Spec
	pod.PriorityClassName = "system-class"
	pod.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms[0].MatchExpressions[0].Operator = v1.NodeSelectorOpNotIn
	x = ExpertConfigFromStatefulSet("prod", live)
	equal(t, x.PriorityManaged, false)
	equal(t, x.NodeNamesManaged, false)
}

func TestPodAndStepStates(t *testing.T) {
	p := testPod(0, "v1", true)
	equal(t, ready(p), true)
	p.Status.Phase = v1.PodPending
	equal(t, ready(p), false)
	p.Status.Phase = v1.PodRunning
	p.Status.Conditions = nil
	equal(t, ready(p), false)
	p.DeletionTimestamp = ptr(meta.Now())
	p.Status.ContainerStatuses = testPod(0, "v1", false).Status.ContainerStatuses
	equal(t, fatalReason([]*v1.Pod{p}, "v1"), "")
	equal(t, podViews([]*v1.Pod{p})[0].Containers[0].Reason, "CrashLoopBackOff")
	names := []string{"fetch", "compile", "publish", "done"}
	pending := steps(names, nil)
	equal(t, pending.Phase, "Pending")
	equal(t, pending.Finished(), false)
	p.Status.InitContainerStatuses = []v1.ContainerStatus{
		{Name: "fetch", State: v1.ContainerState{Terminated: &v1.ContainerStateTerminated{ExitCode: 0}}},
		{Name: "compile", State: v1.ContainerState{Running: &v1.ContainerStateRunning{StartedAt: meta.Now()}}},
		{Name: "publish", State: v1.ContainerState{Waiting: &v1.ContainerStateWaiting{Reason: "PodInitializing"}}},
	}
	snap := steps(names, p)
	equal(t, snap.Steps[0].State, "SUCCEEDED")
	equal(t, snap.Steps[1].State, "RUNNING")
	equal(t, snap.Steps[2].Reason, "PodInitializing")
	equal(t, snap.Steps[3].State, "PENDING")
	p.Status.Phase = v1.PodFailed
	p.Status.InitContainerStatuses[1].State = v1.ContainerState{Terminated: &v1.ContainerStateTerminated{ExitCode: 2, Reason: "Error"}}
	snap = steps(names, p)
	equal(t, snap.Finished(), true)
	equal(t, snap.Steps[1].State, "FAILED")
	equal(t, *snap.Steps[1].ExitCode, 2)
}
