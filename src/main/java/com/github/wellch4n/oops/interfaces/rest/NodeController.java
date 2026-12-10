package com.github.wellch4n.oops.interfaces.rest;

import com.github.wellch4n.oops.application.dto.NodeMetricSnapshot;
import com.github.wellch4n.oops.application.dto.NodeStatusView;
import com.github.wellch4n.oops.application.service.NodeService;
import com.github.wellch4n.oops.interfaces.dto.Result;
import java.util.List;
import org.springframework.security.access.prepost.PreAuthorize;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/nodes")
public class NodeController {

    private final NodeService nodeService;

    public NodeController(NodeService nodeService) {
        this.nodeService = nodeService;
    }

    @GetMapping
    public Result<List<NodeStatusView>> getNodes(@RequestParam String environment) {
        return Result.success(nodeService.getNodes(environment));
    }

    @GetMapping("/metrics")
    public Result<List<NodeMetricSnapshot>> getNodeMetrics(@RequestParam String environment) {
        return Result.success(nodeService.getNodeMetrics(environment));
    }

    @PostMapping("/{name}/schedulable")
    @PreAuthorize("hasRole('ADMIN')")
    public Result<Boolean> setSchedulable(@PathVariable String name,
                                          @RequestParam String environment,
                                          @RequestParam boolean schedulable) {
        nodeService.setSchedulable(environment, name, schedulable);
        return Result.success(true);
    }
}

