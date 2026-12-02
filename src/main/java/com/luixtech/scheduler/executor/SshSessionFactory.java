package com.luixtech.scheduler.executor;

import com.jcraft.jsch.HostKey;
import com.jcraft.jsch.JSch;
import com.jcraft.jsch.JSchException;
import com.jcraft.jsch.Session;
import com.luixtech.scheduler.auth.CredentialConfig;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.enums.AuthType;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Component;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Base64;
import java.util.List;
import java.util.Properties;

/**
 * Creates authenticated JSch SSH sessions with optional host allowlist enforcement
 * and SHA-256 host key fingerprint verification.
 */
@Component
@RequiredArgsConstructor
public class SshSessionFactory {

    private static final int DEFAULT_CONNECT_TIMEOUT_MS = 10_000;

    private final SchedulerProperties schedulerProperties;

    public Session openSession(String host,
                               int port,
                               AuthType authType,
                               CredentialConfig config,
                               int connectTimeoutMs) throws JSchException {
        if (host == null || host.isBlank()) {
            throw new IllegalArgumentException("SSH host is required");
        }
        String normalizedHost = host.trim();
        int resolvedPort = port > 0 && port <= 65535 ? port : 22;
        assertHostAllowed(normalizedHost);

        if (config == null || config.getUsername() == null || config.getUsername().isBlank()) {
            throw new IllegalArgumentException("SSH username is required");
        }

        JSch jsch = new JSch();
        if (authType == AuthType.SSH_PRIVATE_KEY) {
            if (config.getPrivateKey() == null || config.getPrivateKey().isBlank()) {
                throw new IllegalArgumentException("SSH private key is required");
            }
            byte[] keyBytes = config.getPrivateKey().getBytes(StandardCharsets.UTF_8);
            byte[] passphraseBytes = (config.getPassphrase() != null && !config.getPassphrase().isEmpty())
                    ? config.getPassphrase().getBytes(StandardCharsets.UTF_8)
                    : null;
            jsch.addIdentity("scheduler-key", keyBytes, null, passphraseBytes);
        } else if (authType == AuthType.SSH_PASSWORD) {
            if (config.getPassword() == null || config.getPassword().isBlank()) {
                throw new IllegalArgumentException("SSH password is required");
            }
        } else {
            throw new IllegalArgumentException("Unsupported SSH auth type: " + authType);
        }

        Session session = jsch.getSession(config.getUsername().trim(), normalizedHost, resolvedPort);
        if (authType == AuthType.SSH_PASSWORD) {
            session.setPassword(config.getPassword());
        }

        Properties sshProps = new Properties();
        sshProps.put("StrictHostKeyChecking", "no");
        sshProps.put("PreferredAuthentications",
                authType == AuthType.SSH_PRIVATE_KEY
                        ? "publickey"
                        : "password,keyboard-interactive");
        session.setConfig(sshProps);
        session.connect(connectTimeoutMs > 0 ? connectTimeoutMs : DEFAULT_CONNECT_TIMEOUT_MS);

        verifyHostKeyFingerprint(session, config.getHostKeyFingerprint());
        return session;
    }

    public SshConnectionTestResult testConnection(String host,
                                                  int port,
                                                  AuthType authType,
                                                  CredentialConfig config) throws JSchException {
        Session session = openSession(host, port, authType, config, DEFAULT_CONNECT_TIMEOUT_MS);
        try {
            String fingerprint = computeSha256Fingerprint(session.getHostKey());
            return new SshConnectionTestResult(fingerprint, session.getServerVersion());
        } finally {
            session.disconnect();
        }
    }

    public void assertHostAllowed(String host) {
        List<String> allowed = schedulerProperties.getShell().getAllowedHosts();
        if (allowed == null || allowed.isEmpty()) {
            return;
        }
        boolean matched = allowed.stream()
                .filter(h -> h != null && !h.isBlank())
                .anyMatch(h -> h.trim().equalsIgnoreCase(host));
        if (!matched) {
            throw new IllegalArgumentException("SSH host '" + host + "' is not in application.shell.allowed-hosts");
        }
    }

    private void verifyHostKeyFingerprint(Session session, String expectedFingerprint) throws JSchException {
        if (expectedFingerprint == null || expectedFingerprint.isBlank()) {
            return;
        }
        String actual = computeSha256Fingerprint(session.getHostKey());
        String normalizedExpected = normalizeFingerprint(expectedFingerprint);
        if (!normalizedExpected.equals(actual)) {
            session.disconnect();
            throw new JSchException(
                    "SSH host key fingerprint mismatch! Expected " + normalizedExpected + " but got " + actual);
        }
    }

    public static String computeSha256Fingerprint(HostKey hostKey) {
        if (hostKey == null || hostKey.getKey() == null) {
            return "unknown";
        }
        try {
            byte[] decodedKey = Base64.getDecoder().decode(hostKey.getKey());
            byte[] hash = MessageDigest.getInstance("SHA-256").digest(decodedKey);
            String encoded = Base64.getEncoder().withoutPadding().encodeToString(hash);
            return "SHA256:" + encoded;
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("SHA-256 unavailable", e);
        }
    }

    private static String normalizeFingerprint(String raw) {
        String trimmed = raw.trim();
        if (trimmed.startsWith("SHA256:")) {
            return "SHA256:" + trimmed.substring("SHA256:".length()).replace("=", "");
        }
        return "SHA256:" + trimmed.replace("=", "");
    }

    public record SshConnectionTestResult(String hostKeyFingerprint, String serverVersion) {
    }
}
