package com.luixtech.scheduler.alert;

import com.luixtech.scheduler.auth.SecretCryptoService;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.AlertChannel;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.AlertChannelType;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.repository.AlertChannelRepository;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Qualifier;
import org.springframework.stereotype.Service;
import tools.jackson.databind.ObjectMapper;

import java.util.List;
import java.util.concurrent.ExecutorService;

/**
 * Dispatches failure, timeout, and recovery alerts asynchronously to enabled NTFY channels
 * matching configured project groups, event types, and {@code failThreshold}.
 */
@Service
@Slf4j
public class AlertDispatcher {

    private final AlertChannelRepository alertChannelRepository;
    private final SecretCryptoService secretCryptoService;
    private final NtfyAlerter ntfyAlerter;
    private final SchedulerProperties schedulerProperties;
    private final ObjectMapper objectMapper;
    private final ExecutorService virtualExecutor;

    public AlertDispatcher(AlertChannelRepository alertChannelRepository,
                           SecretCryptoService secretCryptoService,
                           NtfyAlerter ntfyAlerter,
                           SchedulerProperties schedulerProperties,
                           ObjectMapper objectMapper,
                           @Qualifier("jobExecutionVirtualExecutor") ExecutorService virtualExecutor) {
        this.alertChannelRepository = alertChannelRepository;
        this.secretCryptoService = secretCryptoService;
        this.ntfyAlerter = ntfyAlerter;
        this.schedulerProperties = schedulerProperties;
        this.objectMapper = objectMapper;
        this.virtualExecutor = virtualExecutor;
    }

    public void notifyFailureAsync(JobDefinition job, JobExecution execution, int consecutiveFailures) {
        if (job == null || execution == null) {
            return;
        }
        if (execution.getStatus() != ExecutionStatus.FAILED && execution.getStatus() != ExecutionStatus.TIMEOUT) {
            return;
        }
        virtualExecutor.submit(() -> dispatchSync(job, execution, consecutiveFailures));
    }

    public void notifyRecoveredAsync(JobDefinition job, JobExecution execution, int previousFailures) {
        if (job == null || execution == null || previousFailures <= 0) {
            return;
        }
        virtualExecutor.submit(() -> dispatchRecoveredSync(job, execution, previousFailures));
    }

    public int dispatchSync(JobDefinition job, JobExecution execution, int consecutiveFailures) {
        List<AlertChannel> channels = alertChannelRepository.findByEnabledTrueAndChannelType(AlertChannelType.NTFY);
        if (channels.isEmpty()) {
            return 0;
        }

        String eventName = execution.getStatus().name();
        AlertPayload payload = new AlertPayload(job, execution, consecutiveFailures, buildDetailUrl(execution.getId()));

        int sent = 0;
        for (AlertChannel channel : channels) {
            int threshold = Math.max(1, channel.getFailThreshold());
            if (consecutiveFailures < threshold) {
                continue;
            }
            try {
                NtfyConfig config = decryptConfig(channel);
                if (!config.supportsEvent(eventName) || !config.matchesProjectGroup(job.getProjectGroup())) {
                    continue;
                }
                ntfyAlerter.sendAlert(config, payload);
                sent++;
                log.info("Dispatched NTFY {} alert via channel [{}] for job [{}] (runId={}, consecutiveFailures={})",
                        eventName, channel.getName(), job.getName(), execution.getId(), consecutiveFailures);
            } catch (Exception e) {
                log.error("Failed to dispatch NTFY alert via channel [{}] for job [{}]: {}",
                        channel.getName(), job.getName(), e.getMessage());
            }
        }
        return sent;
    }

    public int dispatchRecoveredSync(JobDefinition job, JobExecution execution, int previousFailures) {
        List<AlertChannel> channels = alertChannelRepository.findByEnabledTrueAndChannelType(AlertChannelType.NTFY);
        if (channels.isEmpty()) {
            return 0;
        }

        AlertPayload payload = new AlertPayload(job, execution, previousFailures, buildDetailUrl(execution.getId()));

        int sent = 0;
        for (AlertChannel channel : channels) {
            int threshold = Math.max(1, channel.getFailThreshold());
            if (previousFailures < threshold) {
                continue;
            }
            try {
                NtfyConfig config = decryptConfig(channel);
                if (!config.supportsEvent(NtfyConfig.EVENT_RECOVERED) || !config.matchesProjectGroup(job.getProjectGroup())) {
                    continue;
                }
                ntfyAlerter.sendRecovered(config, payload);
                sent++;
                log.info("Dispatched NTFY RECOVERED alert via channel [{}] for job [{}] (runId={}, previousFailures={})",
                        channel.getName(), job.getName(), execution.getId(), previousFailures);
            } catch (Exception e) {
                log.error("Failed to dispatch NTFY recovery alert via channel [{}] for job [{}]: {}",
                        channel.getName(), job.getName(), e.getMessage());
            }
        }
        return sent;
    }

    private NtfyConfig decryptConfig(AlertChannel channel) {
        String json = secretCryptoService.decrypt(channel.getConfigEncrypted());
        return objectMapper.readValue(json, NtfyConfig.class);
    }

    private String buildDetailUrl(String runId) {
        String baseUrl = schedulerProperties.getUrl().getAppUrl();
        if (baseUrl == null || baseUrl.isBlank()) {
            baseUrl = "http://localhost:3005";
        }
        String normalizedBase = baseUrl.endsWith("/") ? baseUrl.substring(0, baseUrl.length() - 1) : baseUrl;
        return normalizedBase + "/logs?open=" + runId;
    }
}
