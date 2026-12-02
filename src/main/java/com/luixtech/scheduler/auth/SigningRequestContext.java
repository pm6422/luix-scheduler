package com.luixtech.scheduler.auth;

import java.net.URI;
import java.util.Locale;

/**
 * Outbound HTTP request metadata used by signature-based credentials such as HMAC_SHA256.
 */
public record SigningRequestContext(
        String method,
        String url,
        String body
) {

    public String normalizedMethod() {
        return (method == null || method.isBlank()) ? "GET" : method.trim().toUpperCase(Locale.ROOT);
    }

    public String pathAndQuery() {
        if (url == null || url.isBlank()) {
            return "/";
        }
        try {
            URI uri = URI.create(url.trim());
            String path = (uri.getRawPath() == null || uri.getRawPath().isEmpty()) ? "/" : uri.getRawPath();
            String query = uri.getRawQuery();
            return (query != null && !query.isEmpty()) ? path + "?" + query : path;
        } catch (IllegalArgumentException e) {
            return "/";
        }
    }

    public String safeBody() {
        return body == null ? "" : body;
    }
}
