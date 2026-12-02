package com.luixtech.scheduler.auth;

import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Clock;
import java.time.Duration;
import java.time.Instant;
import java.util.Base64;
import java.util.concurrent.ConcurrentHashMap;

/**
 * Fetches, caches, and proactively refreshes OAuth2 Client Credentials access tokens (e.g. Passport / Logto M2M).
 */
@Service
@Slf4j
public class OAuth2TokenManager {

    private static final long DEFAULT_EXPIRES_IN_SEC = 3600L;

    private final ObjectMapper objectMapper;
    private final HttpClient httpClient;
    private final Clock clock;

    private final ConcurrentHashMap<String, CachedToken> tokenCache = new ConcurrentHashMap<>();
    private final ConcurrentHashMap<String, Object> refreshLocks = new ConcurrentHashMap<>();

    @Autowired
    public OAuth2TokenManager(ObjectMapper objectMapper) {
        this(objectMapper, Clock.systemUTC());
    }

    OAuth2TokenManager(ObjectMapper objectMapper, Clock clock) {
        this.objectMapper = objectMapper;
        this.clock = clock;
        this.httpClient = HttpClient.newBuilder()
                .connectTimeout(Duration.ofSeconds(10))
                .followRedirects(HttpClient.Redirect.NORMAL)
                .build();
    }

    public String getAccessToken(String credentialId, CredentialConfig config) {
        Instant now = clock.instant();
        CachedToken cached = tokenCache.get(credentialId);
        if (cached != null && cached.isValidAt(now)) {
            return cached.accessToken();
        }

        Object lock = refreshLocks.computeIfAbsent(credentialId, k -> new Object());
        synchronized (lock) {
            now = clock.instant();
            cached = tokenCache.get(credentialId);
            if (cached != null && cached.isValidAt(now)) {
                return cached.accessToken();
            }
            CachedToken fresh = requestNewToken(config);
            tokenCache.put(credentialId, fresh);
            log.info("Fetched fresh OAuth2 access token for credential {} (expiresIn={}s)",
                    credentialId, fresh.expiresInSeconds());
            return fresh.accessToken();
        }
    }

    /**
     * Forces a fresh token exchange against the configured token endpoint (used by connectivity test).
     */
    public CachedToken fetchFreshToken(String credentialId, CredentialConfig config) {
        CachedToken fresh = requestNewToken(config);
        if (credentialId != null && !credentialId.isBlank()) {
            tokenCache.put(credentialId, fresh);
        }
        return fresh;
    }

    public void evict(String credentialId) {
        if (credentialId != null) {
            tokenCache.remove(credentialId);
            refreshLocks.remove(credentialId);
        }
    }

    private CachedToken requestNewToken(CredentialConfig config) {
        if (config == null || isBlank(config.getTokenUrl()) || isBlank(config.getClientId()) || isBlank(config.getClientSecret())) {
            throw new IllegalStateException("OAUTH2_CLIENT_CREDENTIALS requires tokenUrl, clientId, and clientSecret");
        }

        StringBuilder form = new StringBuilder("grant_type=client_credentials");
        if (!isBlank(config.getScope())) {
            form.append("&scope=").append(urlEncode(config.getScope().trim()));
        }
        if (!isBlank(config.getResource())) {
            form.append("&resource=").append(urlEncode(config.getResource().trim()));
        }

        String basicRaw = urlEncode(config.getClientId().trim()) + ":" + urlEncode(config.getClientSecret().trim());
        String basicHeader = "Basic " + Base64.getEncoder().encodeToString(basicRaw.getBytes(StandardCharsets.UTF_8));

        HttpRequest request = HttpRequest.newBuilder()
                .uri(URI.create(config.getTokenUrl().trim()))
                .timeout(Duration.ofSeconds(15))
                .header("Content-Type", "application/x-www-form-urlencoded")
                .header("Accept", "application/json")
                .header("Authorization", basicHeader)
                .POST(HttpRequest.BodyPublishers.ofString(form.toString(), StandardCharsets.UTF_8))
                .build();

        try {
            HttpResponse<String> response = httpClient.send(request, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
            if (response.statusCode() < 200 || response.statusCode() >= 300) {
                String snippet = response.body() != null && response.body().length() > 300
                        ? response.body().substring(0, 300)
                        : response.body();
                throw new IllegalStateException("OAuth2 token endpoint returned HTTP " + response.statusCode() + ": " + snippet);
            }

            JsonNode root = objectMapper.readTree(response.body());
            String accessToken = root.path("access_token").asString("");
            if (accessToken.isBlank()) {
                throw new IllegalStateException("OAuth2 token response did not contain access_token");
            }
            long expiresIn = root.path("expires_in").asLong(DEFAULT_EXPIRES_IN_SEC);
            if (expiresIn <= 0) {
                expiresIn = DEFAULT_EXPIRES_IN_SEC;
            }
            long refreshMargin = Math.min(60L, Math.max(1L, expiresIn / 5));
            Instant refreshAfter = clock.instant().plusSeconds(Math.max(0L, expiresIn - refreshMargin));
            return new CachedToken(accessToken, expiresIn, refreshAfter);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("OAuth2 token fetch interrupted", e);
        } catch (IOException e) {
            throw new IllegalStateException("OAuth2 token endpoint I/O error: " + e.getMessage(), e);
        }
    }

    private String urlEncode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }

    private boolean isBlank(String value) {
        return value == null || value.isBlank();
    }

    public record CachedToken(
            String accessToken,
            long expiresInSeconds,
            Instant refreshAfter
    ) {
        public boolean isValidAt(Instant now) {
            return now.isBefore(refreshAfter);
        }
    }
}
