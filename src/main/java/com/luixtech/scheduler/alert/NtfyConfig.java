package com.luixtech.scheduler.alert;

import com.fasterxml.jackson.annotation.JsonIgnoreProperties;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/**
 * Decrypted JSON config stored inside {@code alert_channel.config_encrypted} for NTFY channels.
 */
@Data
@Builder
@NoArgsConstructor
@AllArgsConstructor
@JsonIgnoreProperties(ignoreUnknown = true)
public class NtfyConfig {

    public static final String EVENT_FAILED = "FAILED";
    public static final String EVENT_TIMEOUT = "TIMEOUT";
    public static final String EVENT_RECOVERED = "RECOVERED";

    @Builder.Default
    private String serverUrl = "https://ntfy.sh";

    private String topic;

    /**
     * Optional access token (e.g. ntfy {@code tk_...}) sent as {@code Authorization: Bearer <token>}.
     */
    private String token;

    /**
     * Ntfy numeric priority (1=min, 2=low, 3=default, 4=high, 5=urgent).
     */
    @Builder.Default
    private int priority = 4;

    /**
     * Enabled alert events: FAILED, TIMEOUT, RECOVERED.
     * Null or empty defaults to [FAILED, TIMEOUT] for backward compatibility.
     */
    @Builder.Default
    private List<String> notifyEvents = new ArrayList<>(List.of(EVENT_FAILED, EVENT_TIMEOUT));

    /**
     * Optional whitelist of project groups. Empty means all project groups.
     */
    @Builder.Default
    private List<String> projectGroups = new ArrayList<>();

    public List<String> effectiveEvents() {
        if (notifyEvents == null || notifyEvents.isEmpty()) {
            return List.of(EVENT_FAILED, EVENT_TIMEOUT);
        }
        return notifyEvents;
    }

    public boolean supportsEvent(String event) {
        if (event == null || event.isBlank()) {
            return false;
        }
        String normalized = event.trim().toUpperCase(Locale.ROOT);
        return effectiveEvents().stream()
                .anyMatch(e -> normalized.equalsIgnoreCase(e));
    }

    public boolean matchesProjectGroup(String projectGroup) {
        if (projectGroups == null || projectGroups.isEmpty()) {
            return true;
        }
        if (projectGroup == null || projectGroup.isBlank()) {
            return false;
        }
        String target = projectGroup.trim();
        return projectGroups.stream()
                .filter(g -> g != null && !g.isBlank())
                .anyMatch(g -> g.trim().equalsIgnoreCase(target));
    }
}
