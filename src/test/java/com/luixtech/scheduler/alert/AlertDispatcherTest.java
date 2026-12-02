package com.luixtech.scheduler.alert;

import com.luixtech.scheduler.auth.SecretCryptoService;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.AlertChannel;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.AlertChannelType;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.repository.AlertChannelRepository;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

import java.util.List;
import java.util.concurrent.Executors;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.times;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class AlertDispatcherTest {

    private AlertChannelRepository repo;
    private SecretCryptoService crypto;
    private NtfyAlerter ntfyAlerter;
    private ObjectMapper objectMapper;
    private AlertDispatcher dispatcher;

    @BeforeEach
    void setUp() {
        repo = mock(AlertChannelRepository.class);
        SchedulerProperties props = new SchedulerProperties();
        props.getSecurity().setEncryptionKey("TestAlertKey2026!");
        crypto = new SecretCryptoService(props);
        ntfyAlerter = mock(NtfyAlerter.class);
        objectMapper = new ObjectMapper();
        dispatcher = new AlertDispatcher(repo, crypto, ntfyAlerter, props, objectMapper,
                Executors.newVirtualThreadPerTaskExecutor());
    }

    @Test
    void respectsConsecutiveFailureThresholdPerChannel() {
        String encrypted = crypto.encrypt(objectMapper.writeValueAsString(
                NtfyConfig.builder().serverUrl("https://ntfy.sh").topic("t1").build()));

        AlertChannel ch1 = AlertChannel.builder()
                .id("c1").name("immediate").channelType(AlertChannelType.NTFY)
                .enabled(true).failThreshold(1).configEncrypted(encrypted).build();
        AlertChannel ch3 = AlertChannel.builder()
                .id("c2").name("strict-3").channelType(AlertChannelType.NTFY)
                .enabled(true).failThreshold(3).configEncrypted(encrypted).build();

        when(repo.findByEnabledTrueAndChannelType(AlertChannelType.NTFY)).thenReturn(List.of(ch1, ch3));

        JobDefinition job = JobDefinition.builder().id("j1").projectGroup("g").name("sync").build();
        JobExecution exec = JobExecution.builder().id("r1").jobId("j1").status(ExecutionStatus.FAILED).build();

        assertThat(dispatcher.dispatchSync(job, exec, 2)).isEqualTo(1);
        verify(ntfyAlerter, times(1)).sendAlert(any(), any());

        assertThat(dispatcher.dispatchSync(job, exec, 3)).isEqualTo(2);
        verify(ntfyAlerter, times(3)).sendAlert(any(), any());
    }

    @Test
    void filtersByProjectGroupEventTypeAndRecovery() {
        String billingTimeoutOnly = crypto.encrypt(objectMapper.writeValueAsString(
                NtfyConfig.builder()
                        .serverUrl("https://ntfy.sh")
                        .topic("billing")
                        .notifyEvents(List.of(NtfyConfig.EVENT_TIMEOUT, NtfyConfig.EVENT_RECOVERED))
                        .projectGroups(List.of("billing"))
                        .build()));

        AlertChannel ch = AlertChannel.builder()
                .id("c-bill").name("billing-only").channelType(AlertChannelType.NTFY)
                .enabled(true).failThreshold(2).configEncrypted(billingTimeoutOnly).build();
        when(repo.findByEnabledTrueAndChannelType(AlertChannelType.NTFY)).thenReturn(List.of(ch));

        JobDefinition otherGroupJob = JobDefinition.builder().id("j1").projectGroup("infra").name("ping").build();
        JobDefinition billingJob = JobDefinition.builder().id("j2").projectGroup("billing").name("settle").build();

        JobExecution timeoutExec = JobExecution.builder().id("r1").jobId("j2").status(ExecutionStatus.TIMEOUT).build();
        JobExecution failedExec = JobExecution.builder().id("r2").jobId("j2").status(ExecutionStatus.FAILED).build();
        JobExecution okExec = JobExecution.builder().id("r3").jobId("j2").status(ExecutionStatus.SUCCEEDED).build();

        // Wrong group -> filtered out
        assertThat(dispatcher.dispatchSync(otherGroupJob, timeoutExec, 3)).isEqualTo(0);
        // Right group, wrong event (FAILED not enabled) -> filtered out
        assertThat(dispatcher.dispatchSync(billingJob, failedExec, 3)).isEqualTo(0);
        // Right group + TIMEOUT + meets threshold -> dispatched
        assertThat(dispatcher.dispatchSync(billingJob, timeoutExec, 2)).isEqualTo(1);
        verify(ntfyAlerter, times(1)).sendAlert(any(), any());

        // Recovery below threshold (previousFailures=1 < 2) -> silent
        assertThat(dispatcher.dispatchRecoveredSync(billingJob, okExec, 1)).isEqualTo(0);
        // Recovery at/above threshold (previousFailures=2 >= 2) -> dispatched
        assertThat(dispatcher.dispatchRecoveredSync(billingJob, okExec, 2)).isEqualTo(1);
        verify(ntfyAlerter, times(1)).sendRecovered(any(), any());
    }
}
