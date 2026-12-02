package com.luixtech.scheduler.executor;

import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.ExecutionMode;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.domain.enums.TriggerType;
import com.sun.net.httpserver.HttpServer;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.io.OutputStream;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.Map;
import java.util.concurrent.atomic.AtomicReference;

import static org.assertj.core.api.Assertions.assertThat;

class HttpJobExecutorTest {

    private HttpServer server;
    private String baseUrl;
    private HttpJobExecutor executor;
    private ObjectMapper objectMapper;

    @BeforeEach
    void setUp() throws IOException {
        objectMapper = new ObjectMapper();
        executor = new HttpJobExecutor(objectMapper, new SchedulerProperties());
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
    void executesPostWithAuthAndTraceHeaders() {
        AtomicReference<String> receivedRunId = new AtomicReference<>();
        AtomicReference<String> receivedAuth = new AtomicReference<>();
        server.createContext("/ok", exchange -> {
            receivedRunId.set(exchange.getRequestHeaders().getFirst("X-Job-Run-Id"));
            receivedAuth.set(exchange.getRequestHeaders().getFirst("X-Scheduler-Key"));
            byte[] resp = "{\"ok\":true}".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(200, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        JobDefinition job = buildJob(baseUrl + "/ok", "POST", "{\"ping\":1}", null, 5);
        ExecutionResult result = executor.execute(new ExecutionContext(
                "run-123", job, Map.of("X-Scheduler-Key", "secret-val"), TriggerType.MANUAL, 1));

        assertThat(result.status()).isEqualTo(ExecutionStatus.SUCCEEDED);
        assertThat(result.httpStatus()).isEqualTo(200);
        assertThat(result.responseSnippet()).isEqualTo("{\"ok\":true}");
        assertThat(receivedRunId.get()).isEqualTo("run-123");
        assertThat(receivedAuth.get()).isEqualTo("secret-val");
    }

    @Test
    void classifies4xxAsNonRetryableAnd5xxAsRetryable() {
        server.createContext("/bad", exchange -> {
            byte[] resp = "unauthorized".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(401, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });
        server.createContext("/err", exchange -> {
            byte[] resp = "boom".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(503, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        ExecutionResult r401 = executor.execute(new ExecutionContext(
                "run-401", buildJob(baseUrl + "/bad", "GET", null, null, 5), Map.of(), TriggerType.SCHEDULED, 1));
        assertThat(r401.status()).isEqualTo(ExecutionStatus.FAILED);
        assertThat(r401.httpStatus()).isEqualTo(401);
        assertThat(r401.retryable()).isFalse();

        ExecutionResult r503 = executor.execute(new ExecutionContext(
                "run-503", buildJob(baseUrl + "/err", "GET", null, null, 5), Map.of(), TriggerType.SCHEDULED, 1));
        assertThat(r503.status()).isEqualTo(ExecutionStatus.FAILED);
        assertThat(r503.httpStatus()).isEqualTo(503);
        assertThat(r503.retryable()).isTrue();
    }

    @Test
    void truncatesLargeResponseTo4KB() {
        String huge = "A".repeat(6000);
        server.createContext("/huge", exchange -> {
            byte[] resp = huge.getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(200, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        ExecutionResult result = executor.execute(new ExecutionContext(
                "run-huge", buildJob(baseUrl + "/huge", "GET", null, "200", 5), Map.of(), TriggerType.MANUAL, 1));
        assertThat(result.status()).isEqualTo(ExecutionStatus.SUCCEEDED);
        assertThat(result.responseSnippet()).endsWith("...[truncated]");
        assertThat(result.responseSnippet().length()).isLessThan(4200);
    }

    @Test
    void sendsCallbackHeadersAndReturnsRunningForAsyncCallbackMode() {
        AtomicReference<String> cbUrl = new AtomicReference<>();
        AtomicReference<String> cbToken = new AtomicReference<>();
        server.createContext("/async", exchange -> {
            cbUrl.set(exchange.getRequestHeaders().getFirst("X-Job-Callback-Url"));
            cbToken.set(exchange.getRequestHeaders().getFirst("X-Job-Callback-Token"));
            byte[] resp = "{\"accepted\":true}".getBytes(StandardCharsets.UTF_8);
            exchange.sendResponseHeaders(202, resp.length);
            try (OutputStream os = exchange.getResponseBody()) {
                os.write(resp);
            }
        });

        JobDefinition job = buildJob(baseUrl + "/async", "POST", "{}", "202", 600);
        job.setExecutionMode(ExecutionMode.ASYNC_CALLBACK);

        ExecutionResult result = executor.execute(new ExecutionContext(
                "run-async", job, Map.of(), TriggerType.MANUAL, 1,
                "https://scheduler.example.com/api/callbacks/run-async", "one-time-tok"));

        assertThat(result.status()).isEqualTo(ExecutionStatus.RUNNING);
        assertThat(result.httpStatus()).isEqualTo(202);
        assertThat(cbUrl.get()).isEqualTo("https://scheduler.example.com/api/callbacks/run-async");
        assertThat(cbToken.get()).isEqualTo("one-time-tok");
    }

    private JobDefinition buildJob(String url, String method, String body, String expectedStatus, int timeoutSec) {
        HttpTargetConfig cfg = HttpTargetConfig.builder()
                .url(url)
                .method(method)
                .body(body)
                .expectedStatus(expectedStatus)
                .build();
        return JobDefinition.builder()
                .id("job-1")
                .projectGroup("test")
                .name("test-job")
                .executorType(ExecutorType.HTTP)
                .targetConfig(objectMapper.writeValueAsString(cfg))
                .timeoutSec(timeoutSec)
                .build();
    }
}
