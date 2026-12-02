package com.luixtech.scheduler.executor;

import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.ExecutionMode;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import lombok.extern.slf4j.Slf4j;
import org.springframework.stereotype.Component;
import tools.jackson.databind.ObjectMapper;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.net.http.HttpTimeoutException;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.HashSet;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

@Component
@Slf4j
public class HttpJobExecutor implements JobExecutor {

    private static final int MAX_RESPONSE_SNIPPET_CHARS = 4096;

    private final ObjectMapper objectMapper;
    private final SchedulerProperties schedulerProperties;
    private final HttpClient httpClient;

    public HttpJobExecutor(ObjectMapper objectMapper, SchedulerProperties schedulerProperties) {
        this.objectMapper = objectMapper;
        this.schedulerProperties = schedulerProperties;
        this.httpClient = HttpClient.newBuilder()
                .connectTimeout(Duration.ofSeconds(10))
                .followRedirects(HttpClient.Redirect.NORMAL)
                .build();
    }

    @Override
    public ExecutorType getType() {
        return ExecutorType.HTTP;
    }

    @Override
    public ExecutionResult execute(ExecutionContext context) {
        JobDefinition job = context.job();
        HttpTargetConfig target;
        try {
            target = objectMapper.readValue(job.getTargetConfig(), HttpTargetConfig.class);
        } catch (Exception e) {
            return ExecutionResult.failed(null, null, "Invalid HTTP target_config JSON: " + e.getMessage(), false);
        }

        if (target.getUrl() == null || target.getUrl().isBlank()) {
            return ExecutionResult.failed(null, null, "Target URL is required", false);
        }

        String method = (target.getMethod() == null || target.getMethod().isBlank())
                ? "POST"
                : target.getMethod().trim().toUpperCase(Locale.ROOT);
        int configuredTimeout = job.getTimeoutSec() > 0
                ? job.getTimeoutSec()
                : schedulerProperties.getEngine().getDefaultTimeoutSec();
        boolean asyncMode = job.getExecutionMode() == ExecutionMode.ASYNC_CALLBACK;
        // For ASYNC_CALLBACK, timeoutSec governs the overall callback deadline; cap the initial 202 trigger request at 60s.
        int timeoutSec = asyncMode ? Math.min(configuredTimeout, 60) : configuredTimeout;

        try {
            HttpRequest.Builder reqBuilder = HttpRequest.newBuilder()
                    .uri(URI.create(target.getUrl().trim()))
                    .timeout(Duration.ofSeconds(timeoutSec));

            boolean hasContentType = false;
            if (target.getHeaders() != null) {
                for (Map.Entry<String, String> entry : target.getHeaders().entrySet()) {
                    if (entry.getKey() != null && !entry.getKey().isBlank() && entry.getValue() != null) {
                        reqBuilder.header(entry.getKey().trim(), entry.getValue());
                        if ("content-type".equalsIgnoreCase(entry.getKey().trim())) {
                            hasContentType = true;
                        }
                    }
                }
            }

            if (context.authHeaders() != null) {
                for (Map.Entry<String, String> entry : context.authHeaders().entrySet()) {
                    reqBuilder.header(entry.getKey(), entry.getValue());
                }
            }

            reqBuilder.header("X-Job-Run-Id", context.runId());
            reqBuilder.header("X-Job-Id", job.getId());
            reqBuilder.header("X-Job-Attempt", String.valueOf(context.attempt()));
            if (asyncMode) {
                if (context.callbackUrl() != null && !context.callbackUrl().isBlank()) {
                    reqBuilder.header("X-Job-Callback-Url", context.callbackUrl());
                }
                if (context.callbackToken() != null && !context.callbackToken().isBlank()) {
                    reqBuilder.header("X-Job-Callback-Token", context.callbackToken());
                }
            }

            String body = target.getBody();
            HttpRequest.BodyPublisher bodyPublisher;
            if (body != null && !body.isEmpty() && supportsBody(method)) {
                if (!hasContentType) {
                    reqBuilder.header("Content-Type", "application/json");
                }
                bodyPublisher = HttpRequest.BodyPublishers.ofString(body, StandardCharsets.UTF_8);
            } else {
                bodyPublisher = HttpRequest.BodyPublishers.noBody();
            }

            reqBuilder.method(method, bodyPublisher);

            HttpResponse<String> response = httpClient.send(
                    reqBuilder.build(),
                    HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));

            int statusCode = response.statusCode();
            String snippet = truncateSnippet(response.body());

            if (isExpectedStatus(statusCode, target.getExpectedStatus())) {
                return asyncMode
                        ? ExecutionResult.accepted(statusCode, snippet)
                        : ExecutionResult.succeeded(statusCode, snippet);
            }

            boolean retryable = statusCode >= 500 && statusCode < 600;
            String wwwAuth = response.headers().firstValue("www-authenticate").orElse(null);
            String errMsg = "Unexpected HTTP status " + statusCode
                    + (target.getExpectedStatus() != null && !target.getExpectedStatus().isBlank()
                    ? " (expected: " + target.getExpectedStatus() + ")"
                    : " (expected: 2xx)")
                    + (wwwAuth != null && !wwwAuth.isBlank() ? " | WWW-Authenticate: " + truncateSnippet(wwwAuth) : "");
            return ExecutionResult.failed(statusCode, snippet, errMsg, retryable);

        } catch (HttpTimeoutException e) {
            return ExecutionResult.timeout("HTTP request timed out after " + timeoutSec + "s: " + e.getMessage());
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            return ExecutionResult.failed(null, null, "HTTP execution interrupted", false);
        } catch (IOException e) {
            return ExecutionResult.failed(null, null, "HTTP I/O error: " + e.getClass().getSimpleName() + ": " + e.getMessage(), true);
        } catch (IllegalArgumentException e) {
            return ExecutionResult.failed(null, null, "Invalid HTTP request configuration: " + e.getMessage(), false);
        }
    }

    private boolean supportsBody(String method) {
        return "POST".equals(method) || "PUT".equals(method) || "PATCH".equals(method) || "DELETE".equals(method);
    }

    private boolean isExpectedStatus(int statusCode, String expectedStatusSpec) {
        if (expectedStatusSpec == null || expectedStatusSpec.isBlank()) {
            return statusCode >= 200 && statusCode < 300;
        }
        Set<Integer> expectedCodes = new HashSet<>();
        for (String part : expectedStatusSpec.split(",")) {
            String trimmed = part.trim();
            if (!trimmed.isEmpty()) {
                try {
                    expectedCodes.add(Integer.parseInt(trimmed));
                } catch (NumberFormatException ignored) {
                    // ignore malformed token
                }
            }
        }
        if (expectedCodes.isEmpty()) {
            return statusCode >= 200 && statusCode < 300;
        }
        return expectedCodes.contains(statusCode);
    }

    static String truncateSnippet(String body) {
        if (body == null) {
            return null;
        }
        if (body.length() <= MAX_RESPONSE_SNIPPET_CHARS) {
            return body;
        }
        return body.substring(0, MAX_RESPONSE_SNIPPET_CHARS) + "\n...[truncated]";
    }
}
