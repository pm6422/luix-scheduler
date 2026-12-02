package com.luixtech.scheduler.executor;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Target configuration JSON for {@code ExecutorType.HTTP} jobs.
 */
@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
@JsonIgnoreProperties(ignoreUnknown = true)
public class HttpTargetConfig {

    private String url;

    @Builder.Default
    private String method = "POST";

    @Builder.Default
    private Map<String, String> headers = new LinkedHashMap<>();

    private String body;

    /**
     * Optional comma-separated expected HTTP status codes (e.g. "200" or "200,202").
     * When blank, any 2xx status code is treated as success.
     */
    private String expectedStatus;
}
