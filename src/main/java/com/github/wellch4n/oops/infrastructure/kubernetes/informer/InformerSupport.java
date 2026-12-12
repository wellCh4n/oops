package com.github.wellch4n.oops.infrastructure.kubernetes.informer;

import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesNodeAffinities;
import com.github.wellch4n.oops.infrastructure.kubernetes.KubernetesRuntimeSpecs;
import com.github.wellch4n.oops.infrastructure.kubernetes.pod.PipelineBuildPod;
import io.fabric8.kubernetes.api.model.Container;
import io.fabric8.kubernetes.api.model.HasMetadata;
import io.fabric8.kubernetes.api.model.ObjectMeta;
import io.fabric8.kubernetes.api.model.Pod;
import io.fabric8.kubernetes.api.model.PodSpec;
import io.fabric8.kubernetes.api.model.PodTemplateSpec;
import io.fabric8.kubernetes.api.model.apps.StatefulSet;
import io.fabric8.kubernetes.api.model.apps.StatefulSetSpec;
import io.fabric8.kubernetes.api.model.batch.v1.Job;
import io.fabric8.kubernetes.api.model.batch.v1.JobSpec;
import io.fabric8.kubernetes.client.KubernetesClientException;
import io.fabric8.kubernetes.client.informers.ExceptionHandler;
import io.fabric8.kubernetes.client.informers.SharedIndexInformer;
import io.fabric8.kubernetes.client.informers.cache.BasicItemStore;
import io.fabric8.kubernetes.client.informers.cache.Cache;
import io.fabric8.kubernetes.client.informers.cache.ItemStore;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.Executor;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.UnaryOperator;
import lombok.extern.slf4j.Slf4j;
import org.apache.commons.lang3.StringUtils;

/**
 * Shared constants, cache trimmers, indexers, and lifecycle helpers for the domain-specific informer groups.
 */
@Slf4j
final class InformerSupport {

    static final String APPLICATION_TYPE_LABEL = "oops.type";
    static final String APPLICATION_NAME_LABEL = "oops.app.name";
    static final String JOB_NAME_LABEL = "job-name";
    static final String APP_KEY_INDEX = "oopsAppKey";
    static final String PIPELINE_ID_INDEX = "oopsPipelineId";
    static final String JOB_NAME_INDEX = "oopsJobName";

    private static final String LAST_APPLIED_CONFIG_ANNOTATION = "kubectl.kubernetes.io/last-applied-configuration";

    private InformerSupport() {
    }

    static void dispatch(Executor dispatchExecutor, Runnable task) {
        try {
            dispatchExecutor.execute(task);
        } catch (RejectedExecutionException _) {
            // Informer manager is shutting down.
        }
    }

    static ExceptionHandler exceptionHandler(String environmentName, String resourceLabel, AtomicBoolean closed) {
        return (isStarted, throwable) -> {
            if (isFatalAuthOrPermissionError(throwable)) {
                log.warn("Stopping {} informer for environment {} due to Kubernetes auth/permission error; "
                        + "falling back to direct API calls: {}", resourceLabel, environmentName, throwable.getMessage());
                return false;
            }
            log.debug("{} informer for environment {} hit error (started={}), will retry: {}",
                    resourceLabel, environmentName, isStarted, throwable.getMessage());
            return !closed.get();
        };
    }

    static boolean isLive(SharedIndexInformer<?> informer, AtomicBoolean closed) {
        return !closed.get()
                && informer != null
                && informer.isRunning()
                && informer.hasSynced()
                && informer.isWatching();
    }

    static boolean isStopped(SharedIndexInformer<?> informer) {
        return informer != null && !informer.isRunning();
    }

    static <T extends HasMetadata> ItemStore<T> trimmingItemStore(UnaryOperator<T> trimmer) {
        return new BasicItemStore<>(Cache::metaNamespaceKeyFunc) {
            @Override
            public T put(String key, T item) {
                return super.put(key, item == null ? null : trimmer.apply(item));
            }
        };
    }

    static Pod trimPodForCache(Pod pod) {
        if (pod == null) {
            return null;
        }
        trimMetadata(pod.getMetadata());
        if (pod.getSpec() != null) {
            PodSpec minimalSpec = new PodSpec();
            minimalSpec.setNodeName(pod.getSpec().getNodeName());
            pod.setSpec(minimalSpec);
        }
        return pod;
    }

    static StatefulSet trimStatefulSetForCache(StatefulSet statefulSet) {
        if (statefulSet == null) {
            return null;
        }
        trimMetadata(statefulSet.getMetadata());
        StatefulSetSpec spec = statefulSet.getSpec();
        if (spec != null) {
            StatefulSetSpec minimalSpec = new StatefulSetSpec();
            minimalSpec.setReplicas(spec.getReplicas());
            if (spec.getTemplate() != null && spec.getTemplate().getSpec() != null) {
                PodSpec originalPodSpec = spec.getTemplate().getSpec();
                PodSpec minimalPodSpec = new PodSpec();
                String serviceAccountName = StringUtils.isNotBlank(originalPodSpec.getServiceAccountName())
                        ? originalPodSpec.getServiceAccountName()
                        : originalPodSpec.getServiceAccount();
                minimalPodSpec.setServiceAccountName(serviceAccountName);
                minimalPodSpec.setPriorityClassName(originalPodSpec.getPriorityClassName());
                minimalPodSpec.setAffinity(KubernetesNodeAffinities.trimForCache(originalPodSpec.getAffinity()));
                List<Container> containers = originalPodSpec.getContainers();
                if (containers != null) {
                    minimalPodSpec.setContainers(containers.stream()
                            .filter(Objects::nonNull)
                            .map(container -> {
                                Container minimal = new Container();
                                minimal.setName(container.getName());
                                minimal.setImage(container.getImage());
                                minimal.setResources(KubernetesRuntimeSpecs.trimCpuAndMemory(container.getResources()));
                                return minimal;
                            })
                            .toList());
                }
                PodTemplateSpec minimalTemplate = new PodTemplateSpec();
                minimalTemplate.setSpec(minimalPodSpec);
                minimalSpec.setTemplate(minimalTemplate);
            }
            statefulSet.setSpec(minimalSpec);
        }
        return statefulSet;
    }

    static Job trimJobForCache(Job job) {
        if (job == null) {
            return null;
        }
        trimMetadata(job.getMetadata());
        JobSpec spec = job.getSpec();
        if (spec != null && spec.getTemplate() != null && spec.getTemplate().getSpec() != null) {
            PodSpec originalPodSpec = spec.getTemplate().getSpec();
            PodSpec minimalPodSpec = new PodSpec();
            if (originalPodSpec.getInitContainers() != null) {
                minimalPodSpec.setInitContainers(originalPodSpec.getInitContainers().stream()
                        .filter(Objects::nonNull)
                        .map(InformerSupport::nameOnlyContainer)
                        .toList());
            }
            if (originalPodSpec.getContainers() != null) {
                minimalPodSpec.setContainers(originalPodSpec.getContainers().stream()
                        .filter(Objects::nonNull)
                        .map(InformerSupport::nameOnlyContainer)
                        .toList());
            }
            PodTemplateSpec minimalTemplate = new PodTemplateSpec();
            minimalTemplate.setSpec(minimalPodSpec);
            JobSpec minimalJobSpec = new JobSpec();
            minimalJobSpec.setTemplate(minimalTemplate);
            job.setSpec(minimalJobSpec);
        }
        return job;
    }

    static List<String> indexApplicationPod(Pod pod) {
        if (pod == null || pod.getMetadata() == null) {
            return List.of();
        }
        String namespace = pod.getMetadata().getNamespace();
        String appName = label(pod, APPLICATION_NAME_LABEL);
        if (StringUtils.isAnyBlank(namespace, appName)) {
            return List.of();
        }
        return List.of(appKey(namespace, appName));
    }

    static List<String> indexPipelineJob(Job job) {
        String pipelineId = label(job, PipelineBuildPod.PIPELINE_ID_LABEL);
        return StringUtils.isBlank(pipelineId) ? List.of() : List.of(pipelineId);
    }

    static List<String> indexPipelinePod(Pod pod) {
        String jobName = label(pod, JOB_NAME_LABEL);
        return StringUtils.isBlank(jobName) ? List.of() : List.of(jobName);
    }

    static String appKey(String namespace, String applicationName) {
        return namespace + "/" + applicationName;
    }

    static String label(HasMetadata resource, String key) {
        if (resource == null || resource.getMetadata() == null || resource.getMetadata().getLabels() == null) {
            return null;
        }
        return resource.getMetadata().getLabels().get(key);
    }

    static void stopQuietly(SharedIndexInformer<?> informer) {
        if (informer == null) {
            return;
        }
        try {
            informer.stop();
        } catch (Exception _) {
        }
    }

    static void closeQuietly(AutoCloseable resource) {
        if (resource == null) {
            return;
        }
        try {
            resource.close();
        } catch (Exception _) {
        }
    }

    private static boolean isFatalAuthOrPermissionError(Throwable throwable) {
        Throwable cursor = throwable;
        while (cursor != null) {
            if (cursor instanceof KubernetesClientException kce) {
                int code = kce.getCode();
                if (code == 401 || code == 403) {
                    return true;
                }
            }
            cursor = cursor.getCause();
        }
        return false;
    }

    private static Container nameOnlyContainer(Container container) {
        Container minimal = new Container();
        minimal.setName(container.getName());
        return minimal;
    }

    private static void trimMetadata(ObjectMeta metadata) {
        if (metadata == null) {
            return;
        }
        metadata.setManagedFields(null);
        Map<String, String> annotations = metadata.getAnnotations();
        if (annotations != null && annotations.containsKey(LAST_APPLIED_CONFIG_ANNOTATION)) {
            Map<String, String> filtered = new LinkedHashMap<>(annotations);
            filtered.remove(LAST_APPLIED_CONFIG_ANNOTATION);
            metadata.setAnnotations(filtered);
        }
    }
}
