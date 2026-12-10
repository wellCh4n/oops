package com.github.wellch4n.oops.application.dto;

import lombok.Data;

@Data
public class NodeStatusView {

    private String name;
    private String hostname;
    private Boolean ready;
    private Boolean schedulable;
    private String roles;
    private String internalIP;
    private String kubeletVersion;
    private String osImage;
    private String containerRuntimeVersion;
    private String cpu;
    private Long cpuAllocatableMillis;
    private String memory;
    private Long memoryAllocatableBytes;
    private String pods;
    private String creationTimestamp;
}

