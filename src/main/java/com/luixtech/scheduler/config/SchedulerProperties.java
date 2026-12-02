package com.luixtech.scheduler.config;

import lombok.Data;
import org.springframework.boot.context.properties.ConfigurationProperties;

import java.util.ArrayList;
import java.util.List;

@Data
@ConfigurationProperties(prefix = "application")
public class SchedulerProperties {

    private final Url url = new Url();
    private final Security security = new Security();
    private final Engine engine = new Engine();
    private final Shell shell = new Shell();

    @Data
    public static class Url {
        private String appUrl = "http://localhost:3005";
    }

    @Data
    public static class Security {
        /**
         * Master key used for AES-256-GCM encryption of stored credentials and alert channel secrets.
         */
        private String encryptionKey = "LuixSchedulerDevMasterKey2026!!";
    }

    @Data
    public static class Engine {
        private int poolSize = 8;
        private int defaultTimeoutSec = 30;
        private int executionRetentionDays = 30;
    }

    @Data
    public static class Shell {
        /**
         * Optional allowlist of SSH target hostnames/IPs. Empty allows any host.
         */
        private List<String> allowedHosts = new ArrayList<>();
        private int maxTimeoutSec = 600;
        private int maxOutputBytes = 16384;
    }
}
