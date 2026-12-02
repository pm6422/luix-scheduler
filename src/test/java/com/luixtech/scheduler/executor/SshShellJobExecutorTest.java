package com.luixtech.scheduler.executor;

import com.luixtech.scheduler.config.SchedulerProperties;
import org.junit.jupiter.api.Test;

import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.util.List;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class SshShellJobExecutorTest {

    @Test
    void buildCommandSafelyQuotesWorkingDir() {
        assertThat(SshShellJobExecutor.buildCommand(null, "echo ok")).isEqualTo("echo ok");
        assertThat(SshShellJobExecutor.buildCommand("/opt/my app", "ls -la"))
                .isEqualTo("cd '/opt/my app' && ls -la");
        assertThat(SshShellJobExecutor.buildCommand("/opt/o'hare", "pwd"))
                .isEqualTo("cd '/opt/o'\\''hare' && pwd");
        assertThatThrownBy(() -> SshShellJobExecutor.buildCommand("/tmp\nrm -rf /", "pwd"))
                .isInstanceOf(IllegalArgumentException.class);
    }

    @Test
    void boundedOutputBufferTruncatesLargeStreams() {
        SshShellJobExecutor.BoundedOutputBuffer buffer = new SshShellJobExecutor.BoundedOutputBuffer(10);
        buffer.drain(new ByteArrayInputStream("0123456789ABCDEF".getBytes(StandardCharsets.UTF_8)));
        assertThat(buffer.toUtf8String()).isEqualTo("0123456789\n...[truncated]");
    }

    @Test
    void hostAllowlistEnforcedWhenConfigured() {
        SchedulerProperties props = new SchedulerProperties();
        props.getShell().setAllowedHosts(List.of("10.0.0.5", "prod.internal"));
        SshSessionFactory factory = new SshSessionFactory(props);

        factory.assertHostAllowed("10.0.0.5");
        factory.assertHostAllowed("PROD.INTERNAL");
        assertThatThrownBy(() -> factory.assertHostAllowed("169.254.169.254"))
                .isInstanceOf(IllegalArgumentException.class)
                .hasMessageContaining("allowed-hosts");
    }
}
