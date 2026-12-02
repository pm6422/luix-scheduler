package com.luixtech.scheduler.auth;

import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.enums.AuthType;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import tools.jackson.databind.ObjectMapper;

import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.Base64;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Decrypts stored credentials and resolves outbound HTTP authentication headers.
 */
@Service
@RequiredArgsConstructor
public class CredentialResolver {

    private static final String DEFAULT_API_KEY_HEADER = "X-API-Key";

    private final SecretCryptoService secretCryptoService;
    private final OAuth2TokenManager oauth2TokenManager;
    private final HmacSigner hmacSigner;
    private final ObjectMapper objectMapper;

    public CredentialConfig decryptConfig(AuthCredential credential) {
        if (credential == null || credential.getConfigEncrypted() == null || credential.getConfigEncrypted().isBlank()) {
            return new CredentialConfig();
        }
        String json = secretCryptoService.decrypt(credential.getConfigEncrypted());
        if (json == null || json.isBlank()) {
            return new CredentialConfig();
        }
        return objectMapper.readValue(json, CredentialConfig.class);
    }

    public String encryptConfig(CredentialConfig config) {
        String json = objectMapper.writeValueAsString(config == null ? new CredentialConfig() : config);
        return secretCryptoService.encrypt(json);
    }

    public Map<String, String> resolveHeaders(AuthCredential credential) {
        return resolveHeaders(credential, null);
    }

    public Map<String, String> resolveHeaders(AuthCredential credential, SigningRequestContext requestContext) {
        if (credential == null || credential.getAuthType() == null || credential.getAuthType() == AuthType.NONE) {
            return Collections.emptyMap();
        }
        CredentialConfig config = decryptConfig(credential);
        Map<String, String> headers = new LinkedHashMap<>();

        switch (credential.getAuthType()) {
            case NONE -> {
                // no headers
            }
            case API_KEY -> {
                String headerName = (config.getHeaderName() == null || config.getHeaderName().isBlank())
                        ? DEFAULT_API_KEY_HEADER
                        : config.getHeaderName().trim();
                if (config.getApiKey() == null || config.getApiKey().isBlank()) {
                    throw new IllegalStateException("API_KEY credential '" + credential.getName() + "' has empty apiKey");
                }
                headers.put(headerName, config.getApiKey());
            }
            case BEARER_TOKEN -> {
                if (config.getToken() == null || config.getToken().isBlank()) {
                    throw new IllegalStateException("BEARER_TOKEN credential '" + credential.getName() + "' has empty token");
                }
                headers.put("Authorization", "Bearer " + config.getToken().trim());
            }
            case BASIC_AUTH -> {
                String username = config.getUsername() == null ? "" : config.getUsername();
                String password = config.getPassword() == null ? "" : config.getPassword();
                String encoded = Base64.getEncoder()
                        .encodeToString((username + ":" + password).getBytes(StandardCharsets.UTF_8));
                headers.put("Authorization", "Basic " + encoded);
            }
            case HMAC_SHA256 -> {
                if (config.getSecret() == null || config.getSecret().isBlank()) {
                    throw new IllegalStateException("HMAC_SHA256 credential '" + credential.getName() + "' has empty secret");
                }
                headers.putAll(hmacSigner.signHeaders(config.getSecret(), Instant.now().getEpochSecond(), requestContext));
            }
            case OAUTH2_CLIENT_CREDENTIALS -> {
                String cacheKey = credential.getId() != null ? credential.getId() : credential.getName();
                String accessToken = oauth2TokenManager.getAccessToken(cacheKey, config);
                headers.put("Authorization", "Bearer " + accessToken);
            }
            case SSH_PRIVATE_KEY, SSH_PASSWORD -> {
                // SSH credentials are consumed directly by SshShellJobExecutor, not as HTTP headers
            }
        }
        return headers;
    }

    public String buildMaskedSummary(AuthCredential credential) {
        if (credential == null || credential.getAuthType() == null) {
            return "-";
        }
        CredentialConfig config = decryptConfig(credential);
        return switch (credential.getAuthType()) {
            case NONE -> "No Auth";
            case API_KEY -> {
                String header = (config.getHeaderName() == null || config.getHeaderName().isBlank())
                        ? DEFAULT_API_KEY_HEADER
                        : config.getHeaderName();
                yield header + ": " + maskSecret(config.getApiKey());
            }
            case BEARER_TOKEN -> "Bearer " + maskSecret(config.getToken());
            case BASIC_AUTH -> (config.getUsername() == null ? "" : config.getUsername()) + " / " + maskSecret(config.getPassword());
            case HMAC_SHA256 -> "HMAC Secret: " + maskSecret(config.getSecret());
            case OAUTH2_CLIENT_CREDENTIALS -> {
                String client = config.getClientId() == null ? "-" : config.getClientId();
                String host = extractHost(config.getTokenUrl());
                yield host != null ? client + " @ " + host : "Client: " + client;
            }
            case SSH_PRIVATE_KEY -> {
                String user = config.getUsername() == null ? "-" : config.getUsername();
                boolean pinned = config.getHostKeyFingerprint() != null && !config.getHostKeyFingerprint().isBlank();
                yield user + " · SSH Key" + (pinned ? " (pinned)" : "");
            }
            case SSH_PASSWORD -> {
                String user = config.getUsername() == null ? "-" : config.getUsername();
                yield user + " / " + maskSecret(config.getPassword());
            }
        };
    }

    private String extractHost(String url) {
        if (url == null || url.isBlank()) {
            return null;
        }
        try {
            return URI.create(url.trim()).getHost();
        } catch (Exception e) {
            return null;
        }
    }

    public static String maskSecret(String secret) {
        if (secret == null || secret.isBlank()) {
            return "(empty)";
        }
        if (secret.length() <= 6) {
            return "******";
        }
        return secret.substring(0, 3) + "••••" + secret.substring(secret.length() - 3);
    }
}
