package com.luixtech.scheduler.service;

import com.luixtech.scheduler.auth.CredentialConfig;
import com.luixtech.scheduler.auth.CredentialResolver;
import com.luixtech.scheduler.auth.OAuth2TokenManager;
import com.luixtech.scheduler.auth.SigningRequestContext;
import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.enums.AuthType;
import com.luixtech.scheduler.executor.SshSessionFactory;
import com.luixtech.scheduler.repository.AuthCredentialRepository;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

@Service
@RequiredArgsConstructor
public class CredentialService {

    private final AuthCredentialRepository authCredentialRepository;
    private final JobDefinitionRepository jobDefinitionRepository;
    private final CredentialResolver credentialResolver;
    private final OAuth2TokenManager oauth2TokenManager;
    private final SshSessionFactory sshSessionFactory;
    private final MessageHelper messages;

    private final HttpClient testHttpClient = HttpClient.newBuilder()
            .connectTimeout(Duration.ofSeconds(5))
            .followRedirects(HttpClient.Redirect.NORMAL)
            .build();

    @Transactional(readOnly = true)
    public List<CredentialView> listAllViews() {
        return authCredentialRepository.findAllByOrderByNameAsc().stream()
                .map(c -> new CredentialView(
                        c.getId(),
                        c.getName(),
                        c.getAuthType(),
                        c.getDescription(),
                        c.getAuthType() == AuthType.NONE
                                ? messages.get("common.noAuth")
                                : credentialResolver.buildMaskedSummary(c),
                        jobDefinitionRepository.countByCredentialId(c.getId()),
                        c.getUpdatedAt()))
                .toList();
    }

    @Transactional(readOnly = true)
    public List<AuthCredential> findAll() {
        return authCredentialRepository.findAllByOrderByNameAsc();
    }

    @Transactional(readOnly = true)
    public AuthCredential getById(String id) {
        return authCredentialRepository.findById(id)
                .orElseThrow(() -> new IllegalArgumentException(messages.get("credentials.error.notFound", id)));
    }

    @Transactional(readOnly = true)
    public CredentialForm toEditForm(String id) {
        AuthCredential credential = getById(id);
        CredentialConfig cfg = credentialResolver.decryptConfig(credential);
        return CredentialForm.builder()
                .id(credential.getId())
                .name(credential.getName())
                .authType(credential.getAuthType())
                .description(credential.getDescription())
                .headerName(cfg.getHeaderName() != null ? cfg.getHeaderName() : "X-API-Key")
                .username(cfg.getUsername())
                .tokenUrl(cfg.getTokenUrl())
                .clientId(cfg.getClientId())
                .scope(cfg.getScope())
                .resource(cfg.getResource())
                .hostKeyFingerprint(cfg.getHostKeyFingerprint())
                .hasStoredSecret(hasSecret(credential.getAuthType(), cfg))
                .build();
    }

    @Transactional
    public AuthCredential create(CredentialForm form) {
        validateForm(form, null);
        CredentialConfig config = buildConfig(form, null);
        AuthCredential credential = AuthCredential.builder()
                .name(form.getName().trim())
                .authType(form.getAuthType())
                .description(trimToNull(form.getDescription()))
                .configEncrypted(credentialResolver.encryptConfig(config))
                .build();
        return authCredentialRepository.save(credential);
    }

    @Transactional
    public AuthCredential update(String id, CredentialForm form) {
        AuthCredential existing = getById(id);
        validateForm(form, id);
        CredentialConfig previousConfig = existing.getAuthType() == form.getAuthType()
                ? credentialResolver.decryptConfig(existing)
                : null;
        CredentialConfig merged = buildConfig(form, previousConfig);

        existing.setName(form.getName().trim());
        existing.setAuthType(form.getAuthType());
        existing.setDescription(trimToNull(form.getDescription()));
        existing.setConfigEncrypted(credentialResolver.encryptConfig(merged));
        AuthCredential saved = authCredentialRepository.save(existing);
        oauth2TokenManager.evict(id);
        return saved;
    }

    @Transactional
    public void delete(String id) {
        long usage = jobDefinitionRepository.countByCredentialId(id);
        if (usage > 0) {
            throw new IllegalStateException(messages.get("credentials.error.inUse", usage));
        }
        oauth2TokenManager.evict(id);
        authCredentialRepository.deleteById(id);
    }

    @Transactional(readOnly = true)
    public CredentialTestResult testCredential(String id, String testUrl) {
        AuthCredential credential = getById(id);
        long start = System.currentTimeMillis();

        if (credential.getAuthType() == AuthType.SSH_PRIVATE_KEY || credential.getAuthType() == AuthType.SSH_PASSWORD) {
            return testSshCredential(credential, testUrl, start);
        }

        Map<String, String> headers = new LinkedHashMap<>();

        try {
            if (credential.getAuthType() == AuthType.OAUTH2_CLIENT_CREDENTIALS) {
                CredentialConfig cfg = credentialResolver.decryptConfig(credential);
                OAuth2TokenManager.CachedToken fresh = oauth2TokenManager.fetchFreshToken(credential.getId(), cfg);
                headers.put("Authorization", "Bearer " + fresh.accessToken());
                if (testUrl == null || testUrl.isBlank()) {
                    long elapsed = System.currentTimeMillis() - start;
                    return new CredentialTestResult(
                            true,
                            messages.get("credentials.test.oauthSuccess",
                                    fresh.expiresInSeconds(),
                                    elapsed,
                                    CredentialResolver.maskSecret(fresh.accessToken())),
                            null,
                            elapsed);
                }
            } else {
                SigningRequestContext signingCtx = new SigningRequestContext(
                        "GET",
                        (testUrl == null || testUrl.isBlank()) ? "/" : testUrl.trim(),
                        "");
                headers.putAll(credentialResolver.resolveHeaders(credential, signingCtx));
            }
        } catch (Exception e) {
            return new CredentialTestResult(false,
                    messages.get("credentials.test.resolveFailed", e.getMessage()),
                    null,
                    System.currentTimeMillis() - start);
        }

        if (testUrl == null || testUrl.isBlank()) {
            long elapsed = System.currentTimeMillis() - start;
            String detail = credential.getAuthType() == AuthType.HMAC_SHA256
                    ? messages.get("credentials.test.hmacLocalOk")
                    : messages.get("credentials.test.headersLocalOk", headers.size());
            return new CredentialTestResult(true, detail, null, elapsed);
        }

        try {
            HttpRequest.Builder req = HttpRequest.newBuilder()
                    .uri(URI.create(testUrl.trim()))
                    .timeout(Duration.ofSeconds(10))
                    .GET();
            headers.forEach(req::header);
            HttpResponse<String> resp = testHttpClient.send(req.build(), HttpResponse.BodyHandlers.ofString());
            long elapsed = System.currentTimeMillis() - start;
            boolean ok = resp.statusCode() >= 200 && resp.statusCode() < 400;
            String msg = ok
                    ? messages.get("credentials.test.httpSuccess", resp.statusCode(), elapsed)
                    : messages.get("credentials.test.httpNonSuccess", resp.statusCode(), elapsed);
            return new CredentialTestResult(ok, msg, resp.statusCode(), elapsed);
        } catch (Exception e) {
            long elapsed = System.currentTimeMillis() - start;
            return new CredentialTestResult(false, messages.get("credentials.test.requestFailed", e.getMessage()), null,
                    elapsed);
        }
    }

    private void validateForm(CredentialForm form, String excludeId) {
        if (form.getName() == null || form.getName().isBlank()) {
            throw new IllegalArgumentException(messages.get("credentials.error.nameRequired"));
        }
        if (form.getAuthType() == null) {
            throw new IllegalArgumentException(messages.get("credentials.error.authTypeRequired"));
        }
        String trimmedName = form.getName().trim();
        boolean duplicate = (excludeId == null)
                ? authCredentialRepository.existsByName(trimmedName)
                : authCredentialRepository.existsByNameAndIdNot(trimmedName, excludeId);
        if (duplicate) {
            throw new IllegalArgumentException(messages.get("credentials.error.duplicateName", trimmedName));
        }
    }

    private CredentialConfig buildConfig(CredentialForm form, CredentialConfig previous) {
        CredentialConfig.CredentialConfigBuilder builder = CredentialConfig.builder();
        switch (form.getAuthType()) {
            case NONE -> {
                // empty
            }
            case API_KEY -> {
                String header = (form.getHeaderName() == null || form.getHeaderName().isBlank())
                        ? "X-API-Key"
                        : form.getHeaderName().trim();
                String apiKey = pickSecret(form.getApiKey(), previous != null ? previous.getApiKey() : null);
                if (apiKey == null || apiKey.isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.apiKeyRequired"));
                }
                builder.headerName(header).apiKey(apiKey);
            }
            case BEARER_TOKEN -> {
                String token = pickSecret(form.getToken(), previous != null ? previous.getToken() : null);
                if (token == null || token.isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.bearerTokenRequired"));
                }
                builder.token(token);
            }
            case BASIC_AUTH -> {
                if (form.getUsername() == null || form.getUsername().isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.basicUserRequired"));
                }
                String password = pickSecret(form.getPassword(), previous != null ? previous.getPassword() : null);
                if (password == null || password.isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.basicPasswordRequired"));
                }
                builder.username(form.getUsername().trim()).password(password);
            }
            case HMAC_SHA256 -> {
                String secret = pickSecret(form.getSecret(), previous != null ? previous.getSecret() : null);
                if (secret == null || secret.isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.hmacSecretRequired"));
                }
                builder.secret(secret);
            }
            case OAUTH2_CLIENT_CREDENTIALS -> {
                if (form.getTokenUrl() == null || form.getTokenUrl().isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.tokenUrlRequired"));
                }
                String tokenUrl = form.getTokenUrl().trim();
                try {
                    URI uri = URI.create(tokenUrl);
                    if (!"http".equalsIgnoreCase(uri.getScheme()) && !"https".equalsIgnoreCase(uri.getScheme())) {
                        throw new IllegalArgumentException(messages.get("credentials.error.tokenUrlScheme"));
                    }
                } catch (IllegalArgumentException e) {
                    if (e.getMessage() != null
                            && e.getMessage().equals(messages.get("credentials.error.tokenUrlScheme"))) {
                        throw e;
                    }
                    throw new IllegalArgumentException(
                            messages.get("credentials.error.tokenUrlInvalid", e.getMessage()));
                }
                if (form.getClientId() == null || form.getClientId().isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.clientIdRequired"));
                }
                String clientSecret = pickSecret(form.getClientSecret(),
                        previous != null ? previous.getClientSecret() : null);
                if (clientSecret == null || clientSecret.isBlank()) {
                    throw new IllegalArgumentException(messages.get("credentials.error.clientSecretRequired"));
                }
                builder.tokenUrl(tokenUrl)
                        .clientId(form.getClientId().trim())
                        .clientSecret(clientSecret)
                        .scope(trimToNull(form.getScope()))
                        .resource(trimToNull(form.getResource()));
            }
            case SSH_PRIVATE_KEY -> {
                if (form.getUsername() == null || form.getUsername().isBlank()) {
                    throw new IllegalArgumentException("SSH username is required");
                }
                String privateKey = pickSecret(form.getPrivateKey(), previous != null ? previous.getPrivateKey() : null);
                if (privateKey == null || privateKey.isBlank()) {
                    throw new IllegalArgumentException("SSH private key is required");
                }
                String passphrase = pickSecret(form.getPassphrase(), previous != null ? previous.getPassphrase() : null);
                builder.username(form.getUsername().trim())
                        .privateKey(privateKey)
                        .passphrase(passphrase)
                        .hostKeyFingerprint(trimToNull(form.getHostKeyFingerprint()));
            }
            case SSH_PASSWORD -> {
                if (form.getUsername() == null || form.getUsername().isBlank()) {
                    throw new IllegalArgumentException("SSH username is required");
                }
                String password = pickSecret(form.getPassword(), previous != null ? previous.getPassword() : null);
                if (password == null || password.isBlank()) {
                    throw new IllegalArgumentException("SSH password is required");
                }
                builder.username(form.getUsername().trim())
                        .password(password)
                        .hostKeyFingerprint(trimToNull(form.getHostKeyFingerprint()));
            }
        }
        return builder.build();
    }

    private CredentialTestResult testSshCredential(AuthCredential credential, String targetHostPort, long start) {
        try {
            CredentialConfig cfg = credentialResolver.decryptConfig(credential);
            if (!hasSecret(credential.getAuthType(), cfg)) {
                return new CredentialTestResult(false, "Stored SSH credential is missing its secret.", null,
                        System.currentTimeMillis() - start);
            }
            if (targetHostPort == null || targetHostPort.isBlank()) {
                return new CredentialTestResult(true,
                        "SSH credential decrypted successfully. Enter host[:port] to test live SSH handshake.",
                        null,
                        System.currentTimeMillis() - start);
            }
            String cleaned = targetHostPort.trim();
            if (cleaned.startsWith("ssh://")) {
                cleaned = cleaned.substring("ssh://".length());
            }
            String host = cleaned;
            int port = 22;
            int colonIdx = cleaned.lastIndexOf(':');
            if (colonIdx > 0 && colonIdx < cleaned.length() - 1) {
                host = cleaned.substring(0, colonIdx).trim();
                port = Integer.parseInt(cleaned.substring(colonIdx + 1).trim());
            }
            SshSessionFactory.SshConnectionTestResult res = sshSessionFactory.testConnection(
                    host, port, credential.getAuthType(), cfg);
            long elapsed = System.currentTimeMillis() - start;
            return new CredentialTestResult(true,
                    "SSH connected to " + host + ":" + port + " in " + elapsed + "ms | Host Key: "
                            + res.hostKeyFingerprint() + " (" + res.serverVersion() + ")",
                    0,
                    elapsed);
        } catch (Exception e) {
            return new CredentialTestResult(false, "SSH connection failed: " + e.getMessage(), null,
                    System.currentTimeMillis() - start);
        }
    }

    private String pickSecret(String incoming, String existing) {
        if (incoming != null && !incoming.isBlank()) {
            return incoming.trim();
        }
        return existing;
    }

    private boolean hasSecret(AuthType type, CredentialConfig cfg) {
        return switch (type) {
            case API_KEY -> cfg.getApiKey() != null && !cfg.getApiKey().isBlank();
            case BEARER_TOKEN -> cfg.getToken() != null && !cfg.getToken().isBlank();
            case BASIC_AUTH -> cfg.getPassword() != null && !cfg.getPassword().isBlank();
            case HMAC_SHA256 -> cfg.getSecret() != null && !cfg.getSecret().isBlank();
            case OAUTH2_CLIENT_CREDENTIALS -> cfg.getClientSecret() != null && !cfg.getClientSecret().isBlank();
            case SSH_PRIVATE_KEY -> cfg.getPrivateKey() != null && !cfg.getPrivateKey().isBlank();
            case SSH_PASSWORD -> cfg.getPassword() != null && !cfg.getPassword().isBlank();
            default -> false;
        };
    }

    private String trimToNull(String value) {
        if (value == null || value.isBlank()) {
            return null;
        }
        return value.trim();
    }

    public record CredentialView(
            String id,
            String name,
            AuthType authType,
            String description,
            String maskedSummary,
            long usageCount,
            Instant updatedAt) {
    }

    public record CredentialTestResult(
            boolean success,
            String message,
            Integer httpStatus,
            long durationMs) {
    }

    @Data
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class CredentialForm {
        private String id;
        private String name;
        @Builder.Default
        private AuthType authType = AuthType.NONE;
        private String description;
        @Builder.Default
        private String headerName = "X-API-Key";
        private String apiKey;
        private String token;
        private String username;
        private String password;
        private String secret;
        private String tokenUrl;
        private String clientId;
        private String clientSecret;
        private String scope;
        private String resource;
        private String privateKey;
        private String passphrase;
        private String hostKeyFingerprint;
        private Boolean hasStoredSecret;
    }
}
