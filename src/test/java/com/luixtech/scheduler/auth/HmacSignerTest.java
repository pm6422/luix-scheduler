package com.luixtech.scheduler.auth;

import org.junit.jupiter.api.Test;

import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;

class HmacSignerTest {

    private final HmacSigner signer = new HmacSigner();

    @Test
    void signsCanonicalPayloadDeterministically() {
        SigningRequestContext ctx = new SigningRequestContext(
                "post",
                "https://api.example.com/api/tasks/sync?dryRun=true",
                "{\"action\":\"sync\"}");

        long ts = 1795340000L;
        Map<String, String> headers = signer.signHeaders("super-secret", ts, ctx);

        assertThat(headers).containsEntry(HmacSigner.HEADER_TIMESTAMP, "1795340000");
        assertThat(headers.get(HmacSigner.HEADER_SIGNATURE)).startsWith("sha256=");

        String expectedCanonical = "1795340000.POST./api/tasks/sync?dryRun=true.{\"action\":\"sync\"}";
        assertThat(signer.buildCanonicalPayload(ts, ctx)).isEqualTo(expectedCanonical);
        assertThat(headers.get(HmacSigner.HEADER_SIGNATURE))
                .isEqualTo("sha256=" + signer.computeHex("super-secret", expectedCanonical));
    }

    @Test
    void detectsBodyOrPathTampering() {
        long ts = 1795340000L;
        String sig1 = signer.signHeaders("sec", ts,
                new SigningRequestContext("POST", "https://example.com/a", "{\"x\":1}"))
                .get(HmacSigner.HEADER_SIGNATURE);
        String sig2 = signer.signHeaders("sec", ts,
                new SigningRequestContext("POST", "https://example.com/a", "{\"x\":2}"))
                .get(HmacSigner.HEADER_SIGNATURE);
        String sig3 = signer.signHeaders("sec", ts,
                new SigningRequestContext("POST", "https://example.com/b", "{\"x\":1}"))
                .get(HmacSigner.HEADER_SIGNATURE);

        assertThat(sig1).isNotEqualTo(sig2);
        assertThat(sig1).isNotEqualTo(sig3);
    }
}
