package com.luixtech.scheduler.auth;

import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.time.Clock;
import java.time.Instant;
import java.time.ZoneOffset;
import java.util.Base64;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class OAuth2TokenManagerTest {

    private HttpServer server;
    private String tokenUrl;
    private ObjectMapper objectMapper;

    @BeforeEach
    void setUp() throws IOException {
        objectMapper = new ObjectMapper();
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.start();
        tokenUrl = "http://127.0.0.1:" + server.getAddress().getPort() + "/oidc/token";
    }

    @AfterEach
    void tearDown() {
        if (server != null) {
            server.stop(0);
        }
    }

    @Test
    void fetchesCachesAndRefreshesTokenWithResourceAndScope() {
        AtomicInteger callCount = new AtomicInteger();
        AtomicReference<String> receivedAuth = new AtomicReference<>();
        AtomicReference<String> receivedBody = new AtomicReference<>();

        server.createContext("/oidc/token", exchange -> {
            int n = callCount.incrementAndGet();
            receivedAuth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            receivedBody.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            String json = "{\"access_token\":\"jwt-token-" + n + "\",\"token_type\":\"Bearer\",\"expires_in\":300}";
            byte[] resp = json.getBytes(StandardCharsets.UTF_8);
            exchange.getResponseHeaders().set("Content-Type", "application/json");
            exchange.sendResponseHeaders(200, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        MutableClock clock = new MutableClock(Instant.parse("2026-11-22T10:00:00Z"));
        OAuth2TokenManager manager = new OAuth2TokenManager(objectMapper, clock);

        CredentialConfig cfg = CredentialConfig.builder()
                .tokenUrl(tokenUrl)
                .clientId("m2m-client")
                .clientSecret("m2m-secret")
                .scope("scheduler:run")
                .resource("https://api.example.com")
                .build();

        String token1 = manager.getAccessToken("cred-1", cfg);
        String token2 = manager.getAccessToken("cred-1", cfg);

        assertThat(token1).isEqualTo("jwt-token-1");
        assertThat(token2).isEqualTo("jwt-token-1");
        assertThat(callCount.get()).isEqualTo(1);

        String expectedBasic = "Basic " + Base64.getEncoder()
                .encodeToString("m2m-client:m2m-secret".getBytes(StandardCharsets.UTF_8));
        assertThat(receivedAuth.get()).isEqualTo(expectedBasic);
        assertThat(receivedBody.get())
                .contains("grant_type=client_credentials")
                .contains("scope=scheduler%3Arun")
                .contains("resource=https%3A%2F%2Fapi.example.com");

        // Advance past refresh margin (300 - 60 = 240s) -> triggers proactive refresh
        clock.advanceSeconds(241);
        String token3 = manager.getAccessToken("cred-1", cfg);
        assertThat(token3).isEqualTo("jwt-token-2");
        assertThat(callCount.get()).isEqualTo(2);

        // Evict clears cache immediately
        manager.evict("cred-1");
        String token4 = manager.getAccessToken("cred-1", cfg);
        assertThat(token4).isEqualTo("jwt-token-3");
        assertThat(callCount.get()).isEqualTo(3);
    }

    @Test
    void throwsOnUnauthorizedTokenEndpoint() {
        server.createContext("/oidc/token", exchange -> {
            byte[] resp = "{\"error\":\"invalid_client\"}".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(401, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        OAuth2TokenManager manager = new OAuth2TokenManager(objectMapper);
        CredentialConfig cfg = CredentialConfig.builder()
                .tokenUrl(tokenUrl)
                .clientId("bad")
                .clientSecret("bad")
                .build();

        assertThatThrownBy(() -> manager.getAccessToken("cred-bad", cfg))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("HTTP 401");
    }

    private static class MutableClock extends Clock {
        private Instant current;

        MutableClock(Instant initial) {
            this.current = initial;
        }

        void advanceSeconds(long seconds) {
            this.current = this.current.plusSeconds(seconds);
        }

        @Override
        public ZoneOffset getZone() {
            return ZoneOffset.UTC;
        }

        @Override
        public Clock withZone(java.time.ZoneId zone) {
            return this;
        }

        @Override
        public Instant instant() {
            return current;
        }
    }
}
