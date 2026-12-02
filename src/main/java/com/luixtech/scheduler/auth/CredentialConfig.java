package com.luixtech.scheduler.auth;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

/**
 * Decrypted JSON payload stored inside {@code auth_credential.config_encrypted}.
 */
@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
@JsonIgnoreProperties(ignoreUnknown = true)
public class CredentialConfig {

    // API_KEY
    private String headerName;
    private String apiKey;

    // BEARER_TOKEN
    private String token;

    // BASIC_AUTH
    private String username;
    private String password;

    // HMAC_SHA256
    private String secret;

    // OAUTH2_CLIENT_CREDENTIALS
    private String tokenUrl;
    private String clientId;
    private String clientSecret;
    private String scope;
    private String resource;

    // SSH_PRIVATE_KEY / SSH_PASSWORD (also reuses username & password)
    private String privateKey;
    private String passphrase;
    private String hostKeyFingerprint;
}
