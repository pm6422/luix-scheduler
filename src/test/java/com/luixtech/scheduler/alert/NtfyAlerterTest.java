package com.luixtech.scheduler.alert;

import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class NtfyAlerterTest {

    private HttpServer server;
    private String baseUrl;
    private ObjectMapper objectMapper;
    private NtfyAlerter alerter;

    @BeforeEach
    void setUp() throws IOException {
        objectMapper = new ObjectMapper();
        alerter = new NtfyAlerter();
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.start();
        baseUrl = "http://127.0.0.1:" + server.getAddress().getPort();
    }

    @AfterEach
    void tearDown() {
        if (server != null) {
            server.stop(0);
        }
    }

    @Test
    void publishesUtf8JsonAlertWithBearerToken() {
        AtomicReference<String> receivedAuth = new AtomicReference<>();
        AtomicReference<String> receivedBody = new AtomicReference<>();

        server.createContext("/", exchange -> {
            receivedAuth.set(exchange.getRequestHeaders().getFirst("Authorization"));
            receivedBody.set(new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8));
            byte[] resp = "{\"id\":\"msg-1\"}".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(200, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        NtfyConfig cfg = NtfyConfig.builder()
                .serverUrl(baseUrl)
                .topic("luix-alerts")
                .token("tk_secret_123")
                .priority(4)
                .build();

        JobDefinition job = JobDefinition.builder()
                .id("job-1")
                .projectGroup("data-sync")
                .name("每日数据汇总")
                .build();
        JobExecution exec = JobExecution.builder()
                .id("run-99")
                .jobId("job-1")
                .status(ExecutionStatus.FAILED)
                .httpStatus(500)
                .errorMessage("Internal Server Error")
                .build();

        alerter.sendAlert(cfg, new AlertPayload(job, exec, 3, "https://scheduler.example.com/logs?open=run-99"));

        assertThat(receivedAuth.get()).isEqualTo("Bearer tk_secret_123");
        JsonNode json = objectMapper.readTree(receivedBody.get());
        assertThat(json.path("topic").asString()).isEqualTo("luix-alerts");
        assertThat(json.path("title").asString()).contains("每日数据汇总").contains("Execution Failed");
        assertThat(json.path("message").asString()).contains("Consecutive failures: 3").contains("HTTP 500");
        assertThat(json.path("priority").asInt()).isEqualTo(4);
        assertThat(json.has("click")).isFalse();
        assertThat(json.path("icon").asString()).isEqualTo("https://scheduler.example.com/images/logo.png");
        assertThat(json.path("actions").isArray()).isTrue();
        assertThat(json.path("actions").size()).isEqualTo(1);
        assertThat(json.path("actions").get(0).path("action").asString()).isEqualTo("view");
        assertThat(json.path("actions").get(0).path("label").asString()).isEqualTo("View Log");
        assertThat(json.path("actions").get(0).path("url").asString()).isEqualTo("https://scheduler.example.com/logs?open=run-99");
    }

    @Test
    void throwsOnNon2xxResponse() {
        server.createContext("/", exchange -> {
            byte[] resp = "forbidden".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(403, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        NtfyConfig cfg = NtfyConfig.builder().serverUrl(baseUrl).topic("private").build();
        assertThatThrownBy(() -> alerter.sendTest(cfg, "demo", "http://localhost:3005"))
                .isInstanceOf(IllegalStateException.class)
                .hasMessageContaining("HTTP 403");
    }
}
