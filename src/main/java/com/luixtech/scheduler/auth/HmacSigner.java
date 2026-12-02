package com.luixtech.scheduler.auth;

import org.springframework.stereotype.Component;

import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Generates HMAC-SHA256 request signatures to protect outbound webhooks against tampering and replay attacks.
 *
 * <p>Canonical string: {@code <epochSeconds>.<HTTP_METHOD>.<pathWithQuery>.<bodyOrEmpty>}
 * <p>Headers emitted:
 * <ul>
 *     <li>{@code X-Scheduler-Timestamp}: Unix timestamp in seconds</li>
 *     <li>{@code X-Scheduler-Signature}: {@code sha256=<lowercase hex>}</li>
 * </ul>
 */
@Component
public class HmacSigner {

    public static final String HEADER_TIMESTAMP = "X-Scheduler-Timestamp";
    public static final String HEADER_SIGNATURE = "X-Scheduler-Signature";
    private static final String HMAC_ALGORITHM = "HmacSHA256";

    public Map<String, String> signHeaders(String secret, long epochSeconds, SigningRequestContext context) {
        if (secret == null || secret.isBlank()) {
            throw new IllegalArgumentException("HMAC secret must not be blank");
        }
        SigningRequestContext ctx = context != null ? context : new SigningRequestContext("GET", "/", "");
        String canonical = buildCanonicalPayload(epochSeconds, ctx);
        String signatureHex = computeHex(secret, canonical);

        Map<String, String> headers = new LinkedHashMap<>();
        headers.put(HEADER_TIMESTAMP, String.valueOf(epochSeconds));
        headers.put(HEADER_SIGNATURE, "sha256=" + signatureHex);
        return headers;
    }

    public String buildCanonicalPayload(long epochSeconds, SigningRequestContext ctx) {
        return epochSeconds + "." + ctx.normalizedMethod() + "." + ctx.pathAndQuery() + "." + ctx.safeBody();
    }

    public String computeHex(String secret, String payload) {
        try {
            Mac mac = Mac.getInstance(HMAC_ALGORITHM);
            mac.init(new SecretKeySpec(secret.getBytes(StandardCharsets.UTF_8), HMAC_ALGORITHM));
            byte[] digest = mac.doFinal(payload.getBytes(StandardCharsets.UTF_8));
            return HexFormat.of().formatHex(digest);
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException("Failed to compute HMAC-SHA256 signature", e);
        }
    }
}
