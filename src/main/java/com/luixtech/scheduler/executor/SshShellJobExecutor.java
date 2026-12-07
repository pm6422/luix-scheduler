package com.luixtech.scheduler.executor;

import com.jcraft.jsch.ChannelExec;
import com.jcraft.jsch.JSchException;
import com.jcraft.jsch.Session;
import com.luixtech.scheduler.auth.CredentialConfig;
import com.luixtech.scheduler.auth.CredentialResolver;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.AuthType;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.repository.AuthCredentialRepository;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;
import tools.jackson.databind.ObjectMapper;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.TimeUnit;

/**
 * Executes remote shell commands over SSH using an encrypted {@code SSH_PRIVATE_KEY} or {@code SSH_PASSWORD}
 * credential, with strict timeout enforcement and bounded output streaming.
 */
@Component
@RequiredArgsConstructor
@Slf4j
public class SshShellJobExecutor implements JobExecutor {

    private final ObjectMapper objectMapper;
    private final SchedulerProperties schedulerProperties;
    private final AuthCredentialRepository authCredentialRepository;
    private final CredentialResolver credentialResolver;
    private final SshSessionFactory sshSessionFactory;

    @Override
    public ExecutorType getType() {
        return ExecutorType.SSH_SHELL;
    }

    @Override
    public ExecutionResult execute(ExecutionContext context) {
        JobDefinition job = context.job();
        SshTargetConfig target;
        try {
            target = objectMapper.readValue(job.getTargetConfig(), SshTargetConfig.class);
        } catch (Exception e) {
            return ExecutionResult.failed(null, null, "Invalid SSH target_config JSON: " + e.getMessage(), false);
        }

        if (target.getHost() == null || target.getHost().isBlank()) {
            return ExecutionResult.failed(null, null, "SSH host is required", false);
        }
        if (target.getCommand() == null || target.getCommand().isBlank()) {
            return ExecutionResult.failed(null, null, "SSH command is required", false);
        }
        if (job.getCredentialId() == null || job.getCredentialId().isBlank()) {
            return ExecutionResult.failed(null, null, "An SSH credential is required for SSH_SHELL jobs", false);
        }

        AuthCredential credential = authCredentialRepository.findById(job.getCredentialId()).orElse(null);
        if (credential == null) {
            return ExecutionResult.failed(null, null, "Credential not found: " + job.getCredentialId(), false);
        }
        if (credential.getAuthType() != AuthType.SSH_PRIVATE_KEY && credential.getAuthType() != AuthType.SSH_PASSWORD) {
            return ExecutionResult.failed(null, null,
                    "SSH_SHELL requires SSH_PRIVATE_KEY or SSH_PASSWORD credential (got " + credential.getAuthType() + ")",
                    false);
        }

        CredentialConfig config;
        try {
            config = credentialResolver.decryptConfig(credential);
        } catch (Exception e) {
            return ExecutionResult.failed(null, null, "Failed to decrypt SSH credential: " + e.getMessage(), false);
        }

        int configuredTimeout = job.getTimeoutSec() > 0
                ? job.getTimeoutSec()
                : schedulerProperties.getEngine().getDefaultTimeoutSec();
        int maxTimeout = Math.max(1, schedulerProperties.getShell().getMaxTimeoutSec());
        int timeoutSec = Math.min(configuredTimeout, maxTimeout);
        int maxOutputBytes = Math.max(1024, schedulerProperties.getShell().getMaxOutputBytes());

        String effectiveCommand = buildCommand(target.getWorkingDir(), target.getCommand(), target.getCommandMode());
        int connectTimeoutMs = (int) Math.min(TimeUnit.SECONDS.toMillis(timeoutSec), 15_000L);

        Session session = null;
        ChannelExec channel = null;
        try {
            session = sshSessionFactory.openSession(
                    target.getHost(),
                    target.getPort(),
                    credential.getAuthType(),
                    config,
                    connectTimeoutMs);

            channel = (ChannelExec) session.openChannel("exec");
            channel.setCommand(effectiveCommand);
            channel.setInputStream(null);

            BoundedOutputBuffer outputBuffer = new BoundedOutputBuffer(maxOutputBytes);
            InputStream stdout = channel.getInputStream();
            InputStream stderr = channel.getErrStream();

            channel.connect(connectTimeoutMs);

            Thread stdoutDrainer = Thread.ofVirtual().name("ssh-stdout-" + context.runId())
                    .start(() -> outputBuffer.drain(stdout));
            Thread stderrDrainer = Thread.ofVirtual().name("ssh-stderr-" + context.runId())
                    .start(() -> outputBuffer.drain(stderr));

            long deadlineNanos = System.nanoTime() + TimeUnit.SECONDS.toNanos(timeoutSec);
            while (!channel.isClosed()) {
                if (System.nanoTime() >= deadlineNanos) {
                    channel.disconnect();
                    session.disconnect();
                    joinQuietly(stdoutDrainer, 500);
                    joinQuietly(stderrDrainer, 500);
                    return new ExecutionResult(
                            ExecutionStatus.TIMEOUT,
                            null,
                            outputBuffer.toUtf8String(),
                            "SSH command timed out after " + timeoutSec + "s",
                            true);
                }
                Thread.sleep(50);
            }

            joinQuietly(stdoutDrainer, 1000);
            joinQuietly(stderrDrainer, 1000);

            int exitCode = channel.getExitStatus();
            String output = outputBuffer.toUtf8String();
            if (exitCode == 0) {
                return ExecutionResult.succeeded(0, output);
            }
            return ExecutionResult.failed(exitCode, output, "SSH command exited with code " + exitCode, false);

        } catch (IllegalArgumentException e) {
            return ExecutionResult.failed(null, null, e.getMessage(), false);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            return ExecutionResult.failed(null, null, "SSH execution interrupted", false);
        } catch (JSchException | IOException e) {
            boolean retryable = !(e.getMessage() != null && e.getMessage().contains("fingerprint mismatch"));
            return ExecutionResult.failed(null, null,
                    "SSH error: " + e.getClass().getSimpleName() + ": " + e.getMessage(), retryable);
        } finally {
            if (channel != null && channel.isConnected()) {
                channel.disconnect();
            }
            if (session != null && session.isConnected()) {
                session.disconnect();
            }
        }
    }

    static String buildCommand(String workingDir, String command) {
        return buildCommand(workingDir, command, "COMMAND");
    }

    static String buildCommand(String workingDir, String command, String commandMode) {
        String cmdBody;
        if ("SCRIPT".equalsIgnoreCase(commandMode)) {
            cmdBody = wrapInlineScript(command);
        } else {
            cmdBody = command.trim();
        }
        if (workingDir == null || workingDir.isBlank()) {
            return cmdBody;
        }
        String sanitizedDir = workingDir.trim();
        if (sanitizedDir.contains("\n") || sanitizedDir.contains("\r") || sanitizedDir.contains("\0")) {
            throw new IllegalArgumentException("Working directory must not contain control characters");
        }
        // POSIX-safe single-quote escaping: ' -> '\''
        String quotedDir = "'" + sanitizedDir.replace("'", "'\\''") + "'";
        return "cd " + quotedDir + " && " + cmdBody;
    }

    private static String wrapInlineScript(String rawScript) {
        String normalized = rawScript.replace("\r\n", "\n").replace("\r", "\n");
        String interpreter = detectInterpreter(normalized);
        String delimiter = "LUIX_SCRIPT_EOF";
        int suffix = 1;
        while (normalized.contains(delimiter)) {
            delimiter = "LUIX_SCRIPT_EOF_" + (suffix++);
        }
        StringBuilder sb = new StringBuilder(normalized.length() + 64);
        sb.append(interpreter).append(" -s <<'").append(delimiter).append("'\n");
        sb.append(normalized);
        if (!normalized.endsWith("\n")) {
            sb.append('\n');
        }
        sb.append(delimiter);
        return sb.toString();
    }

    private static String detectInterpreter(String script) {
        int newlineIdx = script.indexOf('\n');
        String firstLine = (newlineIdx >= 0 ? script.substring(0, newlineIdx) : script).trim();
        if (firstLine.startsWith("#!")) {
            String shebang = firstLine.substring(2).trim();
            if (shebang.equals("/bin/sh") || shebang.equals("/usr/bin/env sh") || shebang.endsWith("/sh")) {
                return "sh";
            }
        }
        return "bash";
    }

    private static void joinQuietly(Thread thread, long timeoutMs) {
        try {
            thread.join(timeoutMs);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }

    static final class BoundedOutputBuffer {
        private final int maxBytes;
        private final ByteArrayOutputStream out = new ByteArrayOutputStream();
        private boolean truncated = false;

        BoundedOutputBuffer(int maxBytes) {
            this.maxBytes = maxBytes;
        }

        void drain(InputStream in) {
            byte[] buf = new byte[2048];
            try {
                int read;
                while ((read = in.read(buf)) != -1) {
                    synchronized (this) {
                        int remaining = maxBytes - out.size();
                        if (remaining > 0) {
                            int toWrite = Math.min(read, remaining);
                            out.write(buf, 0, toWrite);
                            if (read > remaining) {
                                truncated = true;
                            }
                        } else {
                            truncated = true;
                        }
                    }
                }
            } catch (IOException ignored) {
                // Closed when channel disconnects
            }
        }

        synchronized String toUtf8String() {
            if (out.size() == 0) {
                return null;
            }
            String text = out.toString(StandardCharsets.UTF_8);
            return truncated ? text + "\n...[truncated]" : text;
        }
    }
}
