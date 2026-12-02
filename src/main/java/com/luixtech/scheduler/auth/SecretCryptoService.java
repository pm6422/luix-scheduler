package com.luixtech.scheduler.auth;

import com.luixtech.core.crypto.AesGcmCrypto;
import com.luixtech.core.crypto.CryptoException;
import com.luixtech.scheduler.config.SchedulerProperties;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.stereotype.Service;

import java.util.Objects;

/**
 * AES-256-GCM authenticated encryption for stored credential and alert channel secrets.
 */
@Service
public class SecretCryptoService {

    private final AesGcmCrypto crypto;

    @Autowired
    public SecretCryptoService(AesGcmCrypto crypto) {
        this.crypto = Objects.requireNonNull(crypto, "crypto must not be null");
    }

    public SecretCryptoService(SchedulerProperties schedulerProperties) {
        String rawKey = schedulerProperties.getSecurity().getEncryptionKey();
        if (rawKey == null || rawKey.isBlank()) {
            throw new IllegalStateException("application.security.encryptionKey must not be blank");
        }
        this.crypto = AesGcmCrypto.ofStandardBase64(rawKey);
    }

    public String encrypt(String plaintext) {
        if (plaintext == null) {
            return "";
        }
        try {
            return crypto.encrypt(plaintext);
        } catch (CryptoException e) {
            throw new IllegalStateException("Failed to encrypt secret payload", e);
        }
    }

    public String decrypt(String encoded) {
        if (encoded == null || encoded.isBlank()) {
            return "{}";
        }
        try {
            return crypto.decrypt(encoded);
        } catch (CryptoException e) {
            throw new IllegalStateException("Failed to decrypt secret payload (check encryptionKey)", e);
        }
    }
}
