package com.github.wellch4n.oops.infrastructure.kubernetes;

import com.github.wellch4n.oops.domain.environment.Environment;
import io.fabric8.kubernetes.client.Config;
import io.fabric8.kubernetes.client.ConfigBuilder;
import io.fabric8.kubernetes.client.KubernetesClient;
import io.fabric8.kubernetes.client.KubernetesClientBuilder;

public final class KubernetesClients {
    private KubernetesClients() {
    }

    private static final int CONNECTION_TIMEOUT_MS = 5_000;
    private static final int REQUEST_TIMEOUT_MS = 10_000;
    private static final int INFORMER_REQUEST_TIMEOUT_MS = 30_000;

    public static KubernetesClient from(Environment.KubernetesApiServer apiServer) {
        return build(apiServer, REQUEST_TIMEOUT_MS);
    }

    /**
     * Long-lived client for {@code SharedIndexInformer} bundles: uses a wider request timeout so initial
     * cluster-wide LIST syncs across multiple OOPS replicas do not time out on large namespaces.
     */
    public static KubernetesClient forInformer(Environment.KubernetesApiServer apiServer) {
        return build(apiServer, INFORMER_REQUEST_TIMEOUT_MS);
    }

    private static KubernetesClient build(Environment.KubernetesApiServer apiServer, int requestTimeoutMs) {
        Config config = new ConfigBuilder()
                .withMasterUrl(apiServer.getUrl())
                .withOauthToken(apiServer.getToken())
                .withTrustCerts(true)
                .withDisableHostnameVerification(true)
                .withConnectionTimeout(CONNECTION_TIMEOUT_MS)
                .withRequestTimeout(requestTimeoutMs)
                .withRequestRetryBackoffLimit(0)
                .build();
        return new KubernetesClientBuilder()
                .withConfig(config)
                .build();
    }
}
