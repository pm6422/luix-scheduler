package com.luixtech.scheduler.executor;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

/**
 * JSON payload stored inside {@code job_definition.target_config} when {@code executor_type = SSH_SHELL}.
 */
@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
@JsonIgnoreProperties(ignoreUnknown = true)
public class SshTargetConfig {

    private String host;

    @Builder.Default
    private int port = 22;

    private String workingDir;

    @Builder.Default
    private String commandMode = "COMMAND";

    private String command;

    public boolean isScriptMode() {
        return "SCRIPT".equalsIgnoreCase(commandMode);
    }
}
