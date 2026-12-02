package com.luixtech.scheduler.alert;

import com.luixtech.core.ntfy.NtfyAction;
import com.luixtech.core.ntfy.NtfyClient;
import com.luixtech.core.ntfy.NtfyException;
import com.luixtech.core.ntfy.NtfyMessage;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;

import java.util.List;

/**
 * Sends failure and test notifications via ntfy's JSON publishing API (full UTF-8 support for Chinese titles/messages).
 */
@Component
@Slf4j
public class NtfyAlerter {

    private final NtfyClient ntfyClient = new NtfyClient();

    public void sendAlert(NtfyConfig config, AlertPayload payload) {
        JobDefinition job = payload.job();
        JobExecution exec = payload.execution();

        String statusLabel = exec.getStatus() == ExecutionStatus.TIMEOUT ? "Execution Timed Out" : "Execution Failed";
        String title = "[Luix Scheduler] " + statusLabel + ": " + job.getName();

        StringBuilder msg = new StringBuilder();
        msg.append("Group: ").append(job.getProjectGroup()).append('\n');
        msg.append("Status: ").append(exec.getStatus());
        if (exec.getHttpStatus() != null) {
            msg.append(" (HTTP ").append(exec.getHttpStatus()).append(')');
        }
        msg.append('\n');
        msg.append("Consecutive failures: ").append(payload.consecutiveFailures()).append('\n');
        msg.append("Run ID: ").append(exec.getId()).append('\n');
        if (exec.getErrorMessage() != null && !exec.getErrorMessage().isBlank()) {
            String err = exec.getErrorMessage();
            if (err.length() > 500) {
                err = err.substring(0, 500) + "...";
            }
            msg.append("Reason: ").append(err);
        }

        List<String> tags = exec.getStatus() == ExecutionStatus.TIMEOUT
                ? List.of("hourglass", "warning")
                : List.of("rotating_light");

        publishJson(config, title, msg.toString(), tags, "View Log", payload.detailUrl());
    }

    public void sendRecovered(NtfyConfig config, AlertPayload payload) {
        JobDefinition job = payload.job();
        JobExecution exec = payload.execution();

        String title = "[Luix Scheduler] Recovered: " + job.getName();
        StringBuilder msg = new StringBuilder();
        msg.append("Group: ").append(job.getProjectGroup()).append('\n');
        msg.append("Status: SUCCEEDED");
        if (exec.getHttpStatus() != null) {
            msg.append(" (HTTP ").append(exec.getHttpStatus()).append(')');
        }
        msg.append('\n');
        msg.append("Recovered after ").append(payload.consecutiveFailures()).append(" consecutive failure(s)\n");
        msg.append("Run ID: ").append(exec.getId());

        NtfyConfig recoveryCfg = NtfyConfig.builder()
                .serverUrl(config.getServerUrl())
                .topic(config.getTopic())
                .token(config.getToken())
                .priority(Math.min(config.getPriority() > 0 ? config.getPriority() : 3, 3))
                .build();
        publishJson(recoveryCfg, title, msg.toString(), List.of("white_check_mark"), "View Log", payload.detailUrl());
    }

    public void sendTest(NtfyConfig config, String channelName, String appUrl) {
        String title = "[Luix Scheduler] Test Notification";
        String message = "Alert channel \"" + channelName + "\" is configured properly and connected to ntfy.";
        publishJson(config, title, message, List.of("white_check_mark"), "Open Luix Scheduler", appUrl);
    }

    private void publishJson(NtfyConfig config,
                             String title,
                             String message,
                             List<String> tags,
                             String actionLabel,
                             String actionUrl) {
        if (config == null || config.getTopic() == null || config.getTopic().isBlank()) {
            throw new IllegalArgumentException("ntfy topic is required");
        }
        int priority = (config.getPriority() >= 1 && config.getPriority() <= 5) ? config.getPriority() : 4;

        NtfyMessage.Builder builder = NtfyMessage.builder(config.getTopic().trim())
                .title(title)
                .message(message)
                .priority(priority)
                .tags(tags);

        String iconUrl = NtfyClient.deriveIconUrl(actionUrl, "/images/logo.png");
        if (iconUrl != null) {
            builder.icon(iconUrl);
        }
        if (actionUrl != null && !actionUrl.isBlank()) {
            builder.addAction(NtfyAction.view(
                    (actionLabel == null || actionLabel.isBlank()) ? "View" : actionLabel,
                    actionUrl));
        }

        try {
            ntfyClient.publish(config.getServerUrl(), config.getToken(), builder.build());
        } catch (NtfyException e) {
            throw new IllegalStateException(e.getMessage(), e);
        }
    }
}
