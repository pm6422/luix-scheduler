package com.luixtech.scheduler.domain.enums;

public enum AuthType {
    NONE,
    API_KEY,
    BEARER_TOKEN,
    BASIC_AUTH,
    HMAC_SHA256,
    OAUTH2_CLIENT_CREDENTIALS,
    SSH_PRIVATE_KEY,
    SSH_PASSWORD
}
