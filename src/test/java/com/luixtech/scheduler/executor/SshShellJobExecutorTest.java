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
    void buildCommandWrapsInlineScriptSafely() {
        String script = "#!/usr/bin/env bash\r\nset -euo pipefail\r\necho \"hello $USER\"";
        String wrapped = SshShellJobExecutor.buildCommand("/opt/luix-infra", script, "SCRIPT");
        assertThat(wrapped).isEqualTo(
                "cd '/opt/luix-infra' && bash -s <<'LUIX_SCRIPT_EOF'\n"
                        + "#!/usr/bin/env bash\n"
                        + "set -euo pipefail\n"
                        + "echo \"hello $USER\"\n"
                        + "LUIX_SCRIPT_EOF");

        String shScript = "#!/bin/sh\necho ok";
        assertThat(SshShellJobExecutor.buildCommand(null, shScript, "SCRIPT"))
                .startsWith("sh -s <<'LUIX_SCRIPT_EOF'\n");

        String collidingScript = "echo LUIX_SCRIPT_EOF\necho done";
        assertThat(SshShellJobExecutor.buildCommand(null, collidingScript, "SCRIPT"))
                .startsWith("bash -s <<'LUIX_SCRIPT_EOF_1'\n")
                .endsWith("\nLUIX_SCRIPT_EOF_1");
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
