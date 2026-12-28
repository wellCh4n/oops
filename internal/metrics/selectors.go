package metrics

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/wellch4n/oops/internal/bizerr"
)

// PrometheusSelectors builds and parses the Kubernetes StatefulSet pod naming
// convention ({app}-{ordinal}) shared across the usage charts, resource alerts,
// and environment resource usage aggregates.
//
// Pods are selected by name rather than by the oops.app.name label: kubelet and
// cAdvisor metrics carry no pod labels, and joining against kube_pod_labels
// would force every user to also run kube-state-metrics.

var (
	safeNamePattern       = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	statefulSetPodPattern = regexp.MustCompile(`^(.+)-([0-9]+)$`)
)

const containerFilter = `container!="",container!="POD"`

// StatefulSetPod is a parsed {application}-{ordinal} pod name.
type StatefulSetPod struct {
	ApplicationName string
	Ordinal         int
}

func parseStatefulSetPod(podName string) *StatefulSetPod {
	if strings.TrimSpace(podName) == "" {
		return nil
	}
	matches := statefulSetPodPattern.FindStringSubmatch(podName)
	if matches == nil {
		return nil
	}
	ordinal, err := strconv.Atoi(matches[2])
	if err != nil {
		return nil
	}
	return &StatefulSetPod{ApplicationName: matches[1], Ordinal: ordinal}
}

// podSelector selects every container of the application's pods in one namespace.
// container!="" drops the pod-level rollup series and container!="POD" drops the
// pause container; without both, a pod's usage would be counted two or three times.
func podSelector(namespace, applicationName string) (string, error) {
	if err := requireSafeName(namespace, "namespace"); err != nil {
		return "", err
	}
	if err := requireSafeName(applicationName, "application name"); err != nil {
		return "", err
	}
	return `namespace="` + namespace + `",pod=~"` + applicationName + `-[0-9]+",` + containerFilter, nil
}

func requireSafeName(value, what string) error {
	if !safeNamePattern.MatchString(value) {
		return bizerr.New("Invalid " + what + ": " + value)
	}
	return nil
}
