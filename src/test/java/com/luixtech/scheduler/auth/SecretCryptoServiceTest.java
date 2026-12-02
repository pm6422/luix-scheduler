package com.luixtech.scheduler.auth;

import com.luixtech.scheduler.config.SchedulerProperties;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class SecretCryptoServiceTest {

    private SecretCryptoService cryptoService;

    @BeforeEach
    void setUp() {
        SchedulerProperties props = new SchedulerProperties();
        props.getSecurity().setEncryptionKey("UnitTestMasterKey-2026-Secret!");
        cryptoService = new SecretCryptoService(props);
    }

    @Test
    void encryptAndDecryptRoundTripWithUniqueIv() {
        String plain = "{\"apiKey\":\"sk_live_123456789\"}";
        String enc1 = cryptoService.encrypt(plain);
        String enc2 = cryptoService.encrypt(plain);

        assertThat(enc1).isNotEqualTo(plain);
        assertThat(enc1).isNotEqualTo(enc2);
        assertThat(cryptoService.decrypt(enc1)).isEqualTo(plain);
        assertThat(cryptoService.decrypt(enc2)).isEqualTo(plain);
    }

    @Test
    void decryptFailsWithWrongKey() {
        String enc = cryptoService.encrypt("top-secret");

        SchedulerProperties otherProps = new SchedulerProperties();
        otherProps.getSecurity().setEncryptionKey("DifferentMasterKey-9999");
        SecretCryptoService otherService = new SecretCryptoService(otherProps);

        assertThatThrownBy(() -> otherService.decrypt(enc))
                .isInstanceOf(IllegalStateException.class);
    }
}
