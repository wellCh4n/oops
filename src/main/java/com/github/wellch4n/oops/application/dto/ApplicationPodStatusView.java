package com.github.wellch4n.oops.application.dto;

import java.util.List;
import lombok.Data;

/**
 * @author wellCh4n
 * @date 2025/7/9
 */


@Data
public class ApplicationPodStatusView {

    private String name;
    private String namespace;
    private String status;
    private String podIP;
    private String nodeName;
    private String revision;
    private List<ContainerStatus> containers;

    @Data
    public static class ContainerStatus {
        private String name;
        private String image;
        private Boolean ready;
        private Integer restartCount;
        private String startedAt;
        private String reason;
    }
}
