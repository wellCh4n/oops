package com.github.wellch4n.oops.interfaces.rest;

import com.github.wellch4n.oops.application.dto.EnvironmentResourceUsageReport;
import com.github.wellch4n.oops.application.service.ResourceUsageService;
import com.github.wellch4n.oops.interfaces.dto.Result;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/resources")
public class ResourceUsageController {

    private final ResourceUsageService resourceUsageService;

    public ResourceUsageController(ResourceUsageService resourceUsageService) {
        this.resourceUsageService = resourceUsageService;
    }

    @GetMapping("/usage")
    public Result<EnvironmentResourceUsageReport> getEnvironmentUsage(
            @RequestParam String environment,
            @RequestParam(required = false) String range) {
        return Result.success(resourceUsageService.getEnvironmentUsage(environment, range));
    }
}
