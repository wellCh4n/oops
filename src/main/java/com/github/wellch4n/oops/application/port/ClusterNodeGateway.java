package com.github.wellch4n.oops.application.port;

import com.github.wellch4n.oops.application.dto.NodeMetricSnapshot;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.domain.environment.Environment;
import java.util.List;

public interface ClusterNodeGateway {
    List<NodeStatusView> getNodes(Environment environment);

    List<NodeMetricSnapshot> getNodeMetrics(Environment environment);

    void setSchedulable(Environment environment, String nodeName, boolean schedulable);
}
