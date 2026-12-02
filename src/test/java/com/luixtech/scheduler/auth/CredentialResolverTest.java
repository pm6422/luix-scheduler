package com.luixtech.scheduler.auth;

import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.enums.AuthType;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import tools.jackson.databind.ObjectMapper;

import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.Map;

import static org.assertj.core.api.Assertions.assertThat;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;

class CredentialResolverTest {

    private CredentialResolver resolver;
    private OAuth2TokenManager oauth2TokenManager;

    @BeforeEach
    void setUp() {
        SchedulerProperties props = new SchedulerProperties();
        props.getSecurity().setEncryptionKey("UnitTestKey123456");
        oauth2TokenManager = mock(OAuth2TokenManager.class);
        resolver = new CredentialResolver(
                new SecretCryptoService(props),
                oauth2TokenManager,
                new HmacSigner(),
                new ObjectMapper());
    }

    @Test
    void resolvesApiKeyHeader() {
        AuthCredential cred = AuthCredential.builder()
                .name("svc-key")
                .authType(AuthType.API_KEY)
                .configEncrypted(resolver.encryptConfig(CredentialConfig.builder()
                        .headerName("X-Scheduler-Key")
                        .apiKey("my-secret-key")
                        .build()))
                .build();

        Map<String, String> headers = resolver.resolveHeaders(cred);
        assertThat(headers).containsEntry("X-Scheduler-Key", "my-secret-key");
    }

    @Test
    void resolvesBearerTokenHeader() {
        AuthCredential cred = AuthCredential.builder()
                .name("bearer")
                .authType(AuthType.BEARER_TOKEN)
                .configEncrypted(resolver.encryptConfig(CredentialConfig.builder()
                        .token("jwt-abc-123")
                        .build()))
                .build();

        assertThat(resolver.resolveHeaders(cred))
                .containsEntry("Authorization", "Bearer jwt-abc-123");
    }

    @Test
    void resolvesBasicAuthHeader() {
        AuthCredential cred = AuthCredential.builder()
                .name("basic")
                .authType(AuthType.BASIC_AUTH)
                .configEncrypted(resolver.encryptConfig(CredentialConfig.builder()
                        .username("admin")
                        .password("p@ss")
                        .build()))
                .build();

        String expected = "Basic " + Base64.getEncoder().encodeToString("admin:p@ss".getBytes(StandardCharsets.UTF_8));
        assertThat(resolver.resolveHeaders(cred)).containsEntry("Authorization", expected);
    }

    @Test
    void resolvesHmacSha256Headers() {
        AuthCredential cred = AuthCredential.builder()
                .name("hmac")
                .authType(AuthType.HMAC_SHA256)
                .configEncrypted(resolver.encryptConfig(CredentialConfig.builder()
                        .secret("hmac-secret-key")
                        .build()))
                .build();

        SigningRequestContext ctx = new SigningRequestContext("POST", "https://api.example.com/hook", "{\"ok\":true}");
        Map<String, String> headers = resolver.resolveHeaders(cred, ctx);
        assertThat(headers).containsKeys(HmacSigner.HEADER_TIMESTAMP, HmacSigner.HEADER_SIGNATURE);
        assertThat(headers.get(HmacSigner.HEADER_SIGNATURE)).startsWith("sha256=");
    }

    @Test
    void resolvesOAuth2ClientCredentialsHeader() {
        when(oauth2TokenManager.getAccessToken(eq("cred-oauth2"), any(CredentialConfig.class)))
                .thenReturn("fresh-m2m-jwt");

        AuthCredential cred = AuthCredential.builder()
                .id("cred-oauth2")
                .name("passport-m2m")
                .authType(AuthType.OAUTH2_CLIENT_CREDENTIALS)
                .configEncrypted(resolver.encryptConfig(CredentialConfig.builder()
                        .tokenUrl("https://auth.example.com/oidc/token")
                        .clientId("client-1")
                        .clientSecret("secret-1")
                        .build()))
                .build();

        assertThat(resolver.resolveHeaders(cred))
                .containsEntry("Authorization", "Bearer fresh-m2m-jwt");
    }

    @Test
    void resolvesNoneToEmptyMap() {
        AuthCredential cred = AuthCredential.builder()
                .name("none")
                .authType(AuthType.NONE)
                .configEncrypted(resolver.encryptConfig(new CredentialConfig()))
                .build();

        assertThat(resolver.resolveHeaders(cred)).isEmpty();
    }
}
