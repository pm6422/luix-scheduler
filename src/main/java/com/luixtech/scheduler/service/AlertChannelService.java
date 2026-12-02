package com.luixtech.scheduler.service;

import com.luixtech.scheduler.alert.NtfyAlerter;
import com.luixtech.scheduler.alert.NtfyConfig;
import com.luixtech.scheduler.auth.CredentialResolver;
import com.luixtech.scheduler.auth.SecretCryptoService;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.domain.AlertChannel;
import com.luixtech.scheduler.domain.enums.AlertChannelType;
import com.luixtech.scheduler.repository.AlertChannelRepository;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import tools.jackson.databind.ObjectMapper;

import java.net.URI;
import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

@Service
@RequiredArgsConstructor
public class AlertChannelService {

    private final AlertChannelRepository alertChannelRepository;
    private final SecretCryptoService secretCryptoService;
    private final NtfyAlerter ntfyAlerter;
    private final SchedulerProperties schedulerProperties;
    private final ObjectMapper objectMapper;
    private final MessageHelper messages;

    @Transactional(readOnly = true)
    public List<AlertChannelView> listAllViews() {
        return alertChannelRepository.findAllByOrderByNameAsc().stream()
                .map(this::toView)
                .toList();
    }

    @Transactional(readOnly = true)
    public AlertChannel getById(String id) {
        return alertChannelRepository.findById(id)
                .orElseThrow(() -> new IllegalArgumentException(messages.get("alerts.error.notFound", id)));
    }

    @Transactional(readOnly = true)
    public AlertChannelForm toEditForm(String id) {
        AlertChannel channel = getById(id);
        NtfyConfig cfg = decryptConfig(channel);
        List<String> groups = cfg.getProjectGroups() != null ? cfg.getProjectGroups() : List.of();
        return AlertChannelForm.builder()
                .id(channel.getId())
                .name(channel.getName())
                .enabled(channel.isEnabled())
                .failThreshold(channel.getFailThreshold())
                .serverUrl(cfg.getServerUrl() != null ? cfg.getServerUrl() : "https://ntfy.sh")
                .topic(cfg.getTopic())
                .priority(cfg.getPriority() >= 1 && cfg.getPriority() <= 5 ? cfg.getPriority() : 4)
                .notifyFailed(cfg.supportsEvent(NtfyConfig.EVENT_FAILED))
                .notifyTimeout(cfg.supportsEvent(NtfyConfig.EVENT_TIMEOUT))
                .notifyRecovered(cfg.supportsEvent(NtfyConfig.EVENT_RECOVERED))
                .projectGroupsText(String.join(", ", groups))
                .hasStoredToken(cfg.getToken() != null && !cfg.getToken().isBlank())
                .build();
    }

    @Transactional
    public AlertChannel create(AlertChannelForm form) {
        NtfyConfig cfg = validateAndBuildConfig(form, null);
        AlertChannel channel = AlertChannel.builder()
                .name(form.getName().trim())
                .channelType(AlertChannelType.NTFY)
                .enabled(form.isEnabled())
                .failThreshold(Math.max(1, form.getFailThreshold()))
                .configEncrypted(encryptConfig(cfg))
                .build();
        return alertChannelRepository.save(channel);
    }

    @Transactional
    public AlertChannel update(String id, AlertChannelForm form) {
        AlertChannel existing = getById(id);
        NtfyConfig previous = decryptConfig(existing);
        NtfyConfig merged = validateAndBuildConfig(form, previous);

        existing.setName(form.getName().trim());
        existing.setChannelType(AlertChannelType.NTFY);
        existing.setEnabled(form.isEnabled());
        existing.setFailThreshold(Math.max(1, form.getFailThreshold()));
        existing.setConfigEncrypted(encryptConfig(merged));
        return alertChannelRepository.save(existing);
    }

    @Transactional
    public AlertChannelView toggleEnabled(String id) {
        AlertChannel channel = getById(id);
        channel.setEnabled(!channel.isEnabled());
        return toView(alertChannelRepository.save(channel));
    }

    @Transactional
    public void delete(String id) {
        alertChannelRepository.deleteById(id);
    }

    @Transactional(readOnly = true)
    public TestPushResult sendTestPush(String id) {
        AlertChannel channel = getById(id);
        NtfyConfig cfg = decryptConfig(channel);
        try {
            ntfyAlerter.sendTest(cfg, channel.getName(), schedulerProperties.getUrl().getAppUrl());
            return new TestPushResult(true, messages.get("alerts.toast.testSent", cfg.getServerUrl(), cfg.getTopic()));
        } catch (Exception e) {
            return new TestPushResult(false, messages.get("alerts.toast.testFailed", e.getMessage()));
        }
    }

    private NtfyConfig validateAndBuildConfig(AlertChannelForm form, NtfyConfig previous) {
        if (form.getName() == null || form.getName().isBlank()) {
            throw new IllegalArgumentException(messages.get("alerts.error.nameRequired"));
        }
        String serverUrl = (form.getServerUrl() == null || form.getServerUrl().isBlank())
                ? "https://ntfy.sh"
                : form.getServerUrl().trim();
        try {
            URI uri = URI.create(serverUrl);
            if (!"http".equalsIgnoreCase(uri.getScheme()) && !"https".equalsIgnoreCase(uri.getScheme())) {
                throw new IllegalArgumentException(messages.get("alerts.error.serverUrlScheme"));
            }
        } catch (IllegalArgumentException e) {
            if (e.getMessage() != null && e.getMessage().equals(messages.get("alerts.error.serverUrlScheme"))) {
                throw e;
            }
            throw new IllegalArgumentException(messages.get("alerts.error.serverUrlInvalid", e.getMessage()));
        }
        if (form.getTopic() == null || form.getTopic().isBlank()) {
            throw new IllegalArgumentException(messages.get("alerts.error.topicRequired"));
        }

        List<String> events = new ArrayList<>();
        if (form.isNotifyFailed()) {
            events.add(NtfyConfig.EVENT_FAILED);
        }
        if (form.isNotifyTimeout()) {
            events.add(NtfyConfig.EVENT_TIMEOUT);
        }
        if (form.isNotifyRecovered()) {
            events.add(NtfyConfig.EVENT_RECOVERED);
        }
        if (events.isEmpty()) {
            throw new IllegalArgumentException(messages.get("alerts.error.eventRequired"));
        }

        List<String> projectGroups = parseProjectGroups(form.getProjectGroupsText());

        String token;
        if (Boolean.TRUE.equals(form.getClearToken())) {
            token = null;
        } else if (form.getToken() != null && !form.getToken().isBlank()) {
            token = form.getToken().trim();
        } else {
            token = previous != null ? previous.getToken() : null;
        }

        int priority = (form.getPriority() >= 1 && form.getPriority() <= 5) ? form.getPriority() : 4;
        return NtfyConfig.builder()
                .serverUrl(serverUrl)
                .topic(form.getTopic().trim())
                .token(token)
                .priority(priority)
                .notifyEvents(events)
                .projectGroups(projectGroups)
                .build();
    }

    private List<String> parseProjectGroups(String text) {
        if (text == null || text.isBlank()) {
            return new ArrayList<>();
        }
        Set<String> groups = new LinkedHashSet<>();
        for (String part : text.split("[,，\\s]+")) {
            if (part != null) {
                String trimmed = part.trim();
                if (!trimmed.isEmpty()) {
                    groups.add(trimmed);
                }
            }
        }
        return new ArrayList<>(groups);
    }

    private NtfyConfig decryptConfig(AlertChannel channel) {
        if (channel.getConfigEncrypted() == null || channel.getConfigEncrypted().isBlank()) {
            return new NtfyConfig();
        }
        String json = secretCryptoService.decrypt(channel.getConfigEncrypted());
        return objectMapper.readValue(json, NtfyConfig.class);
    }

    private String encryptConfig(NtfyConfig config) {
        return secretCryptoService.encrypt(objectMapper.writeValueAsString(config));
    }

    private AlertChannelView toView(AlertChannel channel) {
        NtfyConfig cfg = decryptConfig(channel);
        String maskedToken = (cfg.getToken() != null && !cfg.getToken().isBlank())
                ? CredentialResolver.maskSecret(cfg.getToken())
                : null;
        List<String> groups = cfg.getProjectGroups() != null ? cfg.getProjectGroups() : List.of();
        return new AlertChannelView(
                channel.getId(),
                channel.getName(),
                cfg.getServerUrl(),
                cfg.getTopic(),
                maskedToken,
                cfg.getPriority(),
                channel.isEnabled(),
                channel.getFailThreshold(),
                cfg.effectiveEvents(),
                groups,
                channel.getUpdatedAt());
    }

    public record AlertChannelView(
            String id,
            String name,
            String serverUrl,
            String topic,
            String maskedToken,
            int priority,
            boolean enabled,
            int failThreshold,
            List<String> notifyEvents,
            List<String> projectGroups,
            Instant updatedAt
    ) {
    }

    public record TestPushResult(boolean success, String message) {
    }

    @Data
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class AlertChannelForm {
        private String id;
        private String name;
        @Builder.Default
        private boolean enabled = true;
        @Builder.Default
        private int failThreshold = 1;
        @Builder.Default
        private String serverUrl = "https://ntfy.sh";
        private String topic;
        private String token;
        private Boolean clearToken;
        @Builder.Default
        private int priority = 4;
        @Builder.Default
        private boolean notifyFailed = true;
        @Builder.Default
        private boolean notifyTimeout = true;
        @Builder.Default
        private boolean notifyRecovered = false;
        private String projectGroupsText;
        private Boolean hasStoredToken;
    }
}
