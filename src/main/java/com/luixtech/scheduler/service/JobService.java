package com.luixtech.scheduler.service;

import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.enums.AuthType;
import com.luixtech.scheduler.domain.enums.ConcurrencyPolicy;
import com.luixtech.scheduler.domain.enums.ExecutionMode;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.domain.enums.ScheduleType;
import com.luixtech.scheduler.engine.CronScheduleHelper;
import com.luixtech.scheduler.engine.DynamicSchedulerRegistry;
import com.luixtech.scheduler.executor.HttpTargetConfig;
import com.luixtech.scheduler.executor.SshTargetConfig;
import com.luixtech.scheduler.repository.AuthCredentialRepository;
import com.luixtech.scheduler.repository.JobDefinitionRepository;
import lombok.AllArgsConstructor;
import lombok.Builder;
import lombok.Data;
import lombok.NoArgsConstructor;
import lombok.RequiredArgsConstructor;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import tools.jackson.core.type.TypeReference;
import tools.jackson.databind.ObjectMapper;

import java.net.URI;
import java.time.LocalDateTime;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.stream.Collectors;

@Service
@RequiredArgsConstructor
public class JobService {

    private static final DateTimeFormatter HTML_DATETIME_FMT = DateTimeFormatter.ofPattern("yyyy-MM-dd'T'HH:mm");

    private final JobDefinitionRepository jobDefinitionRepository;
    private final AuthCredentialRepository authCredentialRepository;
    private final DynamicSchedulerRegistry dynamicSchedulerRegistry;
    private final ObjectMapper objectMapper;
    private final MessageHelper messages;

    @Transactional(readOnly = true)
    public List<JobView> listJobs(String projectGroup, String keyword) {
        Map<String, String> credentialNames = authCredentialRepository.findAll().stream()
                .collect(Collectors.toMap(c -> c.getId(), c -> c.getName(), (a, b) -> a));

        String groupFilter = (projectGroup == null) ? "" : projectGroup.trim();
        String kw = (keyword == null) ? "" : keyword.trim().toLowerCase(Locale.ROOT);

        return jobDefinitionRepository.findAllByOrderByProjectGroupAscNameAsc().stream()
                .filter(j -> groupFilter.isEmpty() || groupFilter.equals(j.getProjectGroup()))
                .filter(j -> kw.isEmpty()
                        || j.getName().toLowerCase(Locale.ROOT).contains(kw)
                        || j.getProjectGroup().toLowerCase(Locale.ROOT).contains(kw)
                        || (j.getTargetConfig() != null && j.getTargetConfig().toLowerCase(Locale.ROOT).contains(kw)))
                .map(j -> toJobView(j, credentialNames))
                .toList();
    }

    @Transactional(readOnly = true)
    public JobView getJobView(String id) {
        JobDefinition job = getById(id);
        Map<String, String> credentialNames = authCredentialRepository.findAll().stream()
                .collect(Collectors.toMap(c -> c.getId(), c -> c.getName(), (a, b) -> a));
        return toJobView(job, credentialNames);
    }

    @Transactional(readOnly = true)
    public List<String> listProjectGroups() {
        return jobDefinitionRepository.findDistinctProjectGroups();
    }

    @Transactional(readOnly = true)
    public JobDefinition getById(String id) {
        return jobDefinitionRepository.findById(id)
                .orElseThrow(() -> new IllegalArgumentException(messages.get("jobs.error.notFound", id)));
    }

    @Transactional(readOnly = true)
    public JobForm toEditForm(String id) {
        JobDefinition job = getById(id);
        boolean isSsh = job.getExecutorType() == ExecutorType.SSH_SHELL;
        HttpTargetConfig http = isSsh ? new HttpTargetConfig() : parseHttpTarget(job.getTargetConfig());
        SshTargetConfig ssh = isSsh ? parseSshTarget(job.getTargetConfig()) : new SshTargetConfig();
        String onceRunAt = null;
        if (job.getScheduleType() == ScheduleType.ONCE && job.getNextRunAt() != null) {
            ZoneId zone = CronScheduleHelper.parseZone(job.getTimezone());
            onceRunAt = job.getNextRunAt().atZone(zone).format(HTML_DATETIME_FMT);
        }

        return JobForm.builder()
                .id(job.getId())
                .projectGroup(job.getProjectGroup())
                .name(job.getName())
                .enabled(job.isEnabled())
                .scheduleType(job.getScheduleType())
                .cronExpr(job.getCronExpr())
                .intervalSec(job.getIntervalSec() != null ? job.getIntervalSec() : 60)
                .onceRunAt(onceRunAt)
                .timezone(job.getTimezone())
                .executorType(job.getExecutorType())
                .httpUrl(http.getUrl())
                .httpMethod(http.getMethod() != null ? http.getMethod() : "POST")
                .httpHeadersText(formatHeaders(http.getHeaders()))
                .httpBody(http.getBody())
                .httpExpectedStatus(http.getExpectedStatus())
                .sshHost(ssh.getHost())
                .sshPort(ssh.getPort() > 0 ? ssh.getPort() : 22)
                .sshWorkingDir(ssh.getWorkingDir())
                .sshCommandMode(ssh.isScriptMode() ? "SCRIPT" : "COMMAND")
                .sshCommand(ssh.getCommand())
                .credentialId(job.getCredentialId())
                .executionMode(job.getExecutionMode())
                .timeoutSec(job.getTimeoutSec())
                .maxRetries(job.getMaxRetries())
                .retryBackoffSec(job.getRetryBackoffSec())
                .concurrencyPolicy(job.getConcurrencyPolicy())
                .build();
    }

    @Transactional
    public JobDefinition create(JobForm form) {
        JobDefinition job = new JobDefinition();
        applyForm(job, form);
        JobDefinition saved = jobDefinitionRepository.save(job);
        dynamicSchedulerRegistry.scheduleOrReschedule(saved);
        return saved;
    }

    @Transactional
    public JobDefinition update(String id, JobForm form) {
        JobDefinition existing = getById(id);
        applyForm(existing, form);
        JobDefinition saved = jobDefinitionRepository.save(existing);
        dynamicSchedulerRegistry.scheduleOrReschedule(saved);
        return saved;
    }

    @Transactional
    public JobView toggleEnabled(String id) {
        JobDefinition job = getById(id);
        job.setEnabled(!job.isEnabled());
        JobDefinition saved = jobDefinitionRepository.save(job);
        dynamicSchedulerRegistry.scheduleOrReschedule(saved);
        return getJobView(saved.getId());
    }

    @Transactional
    public void delete(String id) {
        dynamicSchedulerRegistry.cancel(id);
        jobDefinitionRepository.deleteById(id);
    }

    public String triggerNow(String id) {
        getById(id);
        return dynamicSchedulerRegistry.triggerNow(id);
    }

    private void applyForm(JobDefinition job, JobForm form) {
        if (form.getProjectGroup() == null || form.getProjectGroup().isBlank()) {
            throw new IllegalArgumentException(messages.get("jobs.error.projectGroupRequired"));
        }
        if (form.getName() == null || form.getName().isBlank()) {
            throw new IllegalArgumentException(messages.get("jobs.error.nameRequired"));
        }
        ScheduleType scheduleType = form.getScheduleType() != null ? form.getScheduleType() : ScheduleType.CRON;
        String timezone = (form.getTimezone() == null || form.getTimezone().isBlank())
                ? CronScheduleHelper.defaultTimezoneId()
                : form.getTimezone().trim();
        if (scheduleType == ScheduleType.FIXED_RATE && (form.getIntervalSec() == null || form.getIntervalSec() < 1)) {
            throw new IllegalArgumentException(messages.get("jobs.error.intervalMin"));
        }
        CronScheduleHelper.validateSchedule(scheduleType, form.getCronExpr(), form.getIntervalSec(), timezone);

        ExecutorType executorType = form.getExecutorType() != null ? form.getExecutorType() : ExecutorType.HTTP;
        String credentialId = (form.getCredentialId() == null || form.getCredentialId().isBlank())
                ? null
                : form.getCredentialId().trim();

        String targetJson;
        ExecutionMode executionMode;
        if (executorType == ExecutorType.SSH_SHELL) {
            if (credentialId == null) {
                throw new IllegalArgumentException("SSH credential is required for SSH_SHELL jobs");
            }
            AuthCredential cred = authCredentialRepository.findById(credentialId)
                    .orElseThrow(() -> new IllegalArgumentException("Credential not found: " + credentialId));
            if (cred.getAuthType() != AuthType.SSH_PRIVATE_KEY && cred.getAuthType() != AuthType.SSH_PASSWORD) {
                throw new IllegalArgumentException("SSH_SHELL requires an SSH_PRIVATE_KEY or SSH_PASSWORD credential");
            }
            targetJson = buildSshTargetJson(form);
            executionMode = ExecutionMode.SYNC;
        } else {
            targetJson = buildHttpTargetJson(form);
            executionMode = form.getExecutionMode() != null ? form.getExecutionMode() : ExecutionMode.SYNC;
        }

        job.setProjectGroup(form.getProjectGroup().trim());
        job.setName(form.getName().trim());
        job.setEnabled(form.isEnabled());
        job.setScheduleType(scheduleType);
        job.setTimezone(timezone);
        job.setCronExpr(scheduleType == ScheduleType.CRON ? form.getCronExpr().trim() : null);
        job.setIntervalSec(scheduleType == ScheduleType.FIXED_RATE ? form.getIntervalSec() : null);

        if (scheduleType == ScheduleType.ONCE) {
            if (form.getOnceRunAt() == null || form.getOnceRunAt().isBlank()) {
                throw new IllegalArgumentException(messages.get("jobs.error.onceRunAtRequired"));
            }
            ZoneId zone = CronScheduleHelper.parseZone(timezone);
            LocalDateTime ldt = LocalDateTime.parse(form.getOnceRunAt().trim(), HTML_DATETIME_FMT);
            job.setNextRunAt(ldt.atZone(zone).toInstant());
        }

        job.setExecutorType(executorType);
        job.setTargetConfig(targetJson);
        job.setCredentialId(credentialId);
        job.setExecutionMode(executionMode);
        job.setTimeoutSec(Math.max(1, form.getTimeoutSec()));
        job.setMaxRetries(Math.max(0, form.getMaxRetries()));
        job.setRetryBackoffSec(Math.max(1, form.getRetryBackoffSec()));
        job.setConcurrencyPolicy(form.getConcurrencyPolicy() != null ? form.getConcurrencyPolicy() : ConcurrencyPolicy.FORBID);
    }

    private String buildHttpTargetJson(JobForm form) {
        if (form.getHttpUrl() == null || form.getHttpUrl().isBlank()) {
            throw new IllegalArgumentException(messages.get("jobs.error.urlRequired"));
        }
        String url = form.getHttpUrl().trim();
        try {
            URI uri = URI.create(url);
            if (!"http".equalsIgnoreCase(uri.getScheme()) && !"https".equalsIgnoreCase(uri.getScheme())) {
                throw new IllegalArgumentException(messages.get("jobs.error.urlScheme"));
            }
        } catch (IllegalArgumentException e) {
            if (e.getMessage() != null && e.getMessage().equals(messages.get("jobs.error.urlScheme"))) {
                throw e;
            }
            throw new IllegalArgumentException(messages.get("jobs.error.urlInvalid", e.getMessage()));
        }

        String method = (form.getHttpMethod() == null || form.getHttpMethod().isBlank())
                ? "POST"
                : form.getHttpMethod().trim().toUpperCase(Locale.ROOT);
        Map<String, String> headers = parseHeaders(form.getHttpHeadersText());

        HttpTargetConfig config = HttpTargetConfig.builder()
                .url(url)
                .method(method)
                .headers(headers)
                .body(form.getHttpBody() == null || form.getHttpBody().isBlank() ? null : form.getHttpBody())
                .expectedStatus(form.getHttpExpectedStatus() == null || form.getHttpExpectedStatus().isBlank()
                        ? null
                        : form.getHttpExpectedStatus().trim())
                .build();
        return objectMapper.writeValueAsString(config);
    }

    public HttpTargetConfig parseHttpTarget(String json) {
        if (json == null || json.isBlank()) {
            return new HttpTargetConfig();
        }
        try {
            return objectMapper.readValue(json, HttpTargetConfig.class);
        } catch (Exception e) {
            return new HttpTargetConfig();
        }
    }

    private String buildSshTargetJson(JobForm form) {
        if (form.getSshHost() == null || form.getSshHost().isBlank()) {
            throw new IllegalArgumentException("SSH host is required");
        }
        if (form.getSshCommand() == null || form.getSshCommand().isBlank()) {
            throw new IllegalArgumentException("SSH command is required");
        }
        int port = form.getSshPort() != null && form.getSshPort() > 0 && form.getSshPort() <= 65535
                ? form.getSshPort()
                : 22;
        String mode = "SCRIPT".equalsIgnoreCase(form.getSshCommandMode()) ? "SCRIPT" : "COMMAND";
        String normalizedCommand = "SCRIPT".equals(mode)
                ? form.getSshCommand().replace("\r\n", "\n").replace("\r", "\n")
                : form.getSshCommand().trim();
        SshTargetConfig config = SshTargetConfig.builder()
                .host(form.getSshHost().trim())
                .port(port)
                .workingDir(form.getSshWorkingDir() == null || form.getSshWorkingDir().isBlank()
                        ? null
                        : form.getSshWorkingDir().trim())
                .commandMode(mode)
                .command(normalizedCommand)
                .build();
        return objectMapper.writeValueAsString(config);
    }

    public SshTargetConfig parseSshTarget(String json) {
        if (json == null || json.isBlank()) {
            return new SshTargetConfig();
        }
        try {
            return objectMapper.readValue(json, SshTargetConfig.class);
        } catch (Exception e) {
            return new SshTargetConfig();
        }
    }

    private Map<String, String> parseHeaders(String text) {
        Map<String, String> headers = new LinkedHashMap<>();
        if (text == null || text.isBlank()) {
            return headers;
        }
        String trimmed = text.trim();
        if (trimmed.startsWith("{")) {
            try {
                Map<String, String> parsed = objectMapper.readValue(trimmed, new TypeReference<>() {});
                if (parsed != null) {
                    headers.putAll(parsed);
                }
                return headers;
            } catch (Exception e) {
                throw new IllegalArgumentException(messages.get("jobs.error.headersJsonInvalid", e.getMessage()));
            }
        }
        for (String line : trimmed.split("\\r?\\n")) {
            String l = line.trim();
            if (l.isEmpty() || l.startsWith("#")) {
                continue;
            }
            int idx = l.indexOf(':');
            if (idx <= 0) {
                throw new IllegalArgumentException(messages.get("jobs.error.headerLineInvalid", l));
            }
            headers.put(l.substring(0, idx).trim(), l.substring(idx + 1).trim());
        }
        return headers;
    }

    private String formatHeaders(Map<String, String> headers) {
        if (headers == null || headers.isEmpty()) {
            return "";
        }
        return headers.entrySet().stream()
                .map(e -> e.getKey() + ": " + e.getValue())
                .collect(Collectors.joining("\n"));
    }

    private JobView toJobView(JobDefinition job, Map<String, String> credentialNames) {
        String targetSummary;
        if (job.getExecutorType() == ExecutorType.SSH_SHELL) {
            SshTargetConfig ssh = parseSshTarget(job.getTargetConfig());
            String hostPart = (ssh.getHost() != null ? ssh.getHost() : "-")
                    + (ssh.getPort() > 0 && ssh.getPort() != 22 ? ":" + ssh.getPort() : "");
            String cmdPreview;
            if (ssh.isScriptMode() && ssh.getCommand() != null) {
                long lineCount = ssh.getCommand().lines().count();
                cmdPreview = "Inline script (" + lineCount + (lineCount == 1 ? " line)" : " lines)");
            } else {
                cmdPreview = ssh.getCommand() != null
                        ? ssh.getCommand().lines().findFirst().orElse("").trim()
                        : "";
                if (cmdPreview.length() > 48) {
                    cmdPreview = cmdPreview.substring(0, 48) + "…";
                }
            }
            targetSummary = "ssh://" + hostPart + (cmdPreview.isEmpty() ? "" : " · " + cmdPreview);
        } else {
            HttpTargetConfig http = parseHttpTarget(job.getTargetConfig());
            targetSummary = (http.getMethod() != null ? http.getMethod() + " " : "")
                    + (http.getUrl() != null ? http.getUrl() : "-");
        }
        String scheduleSummary = switch (job.getScheduleType()) {
            case CRON -> job.getCronExpr();
            case FIXED_RATE -> messages.get("jobs.schedule.everySeconds", job.getIntervalSec());
            case ONCE -> messages.get("jobs.schedule.once");
        };
        return new JobView(
                job,
                targetSummary,
                scheduleSummary,
                job.getCredentialId() != null ? credentialNames.get(job.getCredentialId()) : null,
                dynamicSchedulerRegistry.isRunning(job.getId()),
                dynamicSchedulerRegistry.isScheduled(job.getId())
        );
    }

    public record JobView(
            JobDefinition job,
            String targetSummary,
            String scheduleSummary,
            String credentialName,
            boolean running,
            boolean scheduled
    ) {
    }

    @Data
    @Builder
    @NoArgsConstructor
    @AllArgsConstructor
    public static class JobForm {
        private String id;
        private String projectGroup;
        private String name;
        @Builder.Default
        private boolean enabled = true;
        @Builder.Default
        private ScheduleType scheduleType = ScheduleType.CRON;
        @Builder.Default
        private String cronExpr = "0 * * * * *";
        @Builder.Default
        private Integer intervalSec = 60;
        private String onceRunAt;
        @Builder.Default
        private String timezone = CronScheduleHelper.defaultTimezoneId();
        @Builder.Default
        private ExecutorType executorType = ExecutorType.HTTP;
        private String httpUrl;
        @Builder.Default
        private String httpMethod = "POST";
        private String httpHeadersText;
        private String httpBody;
        private String httpExpectedStatus;
        private String sshHost;
        @Builder.Default
        private Integer sshPort = 22;
        private String sshWorkingDir;
        @Builder.Default
        private String sshCommandMode = "COMMAND";
        private String sshCommand;
        private String credentialId;
        @Builder.Default
        private ExecutionMode executionMode = ExecutionMode.SYNC;
        @Builder.Default
        private int timeoutSec = 30;
        @Builder.Default
        private int maxRetries = 0;
        @Builder.Default
        private int retryBackoffSec = 5;
        @Builder.Default
        private ConcurrencyPolicy concurrencyPolicy = ConcurrencyPolicy.FORBID;
    }
}
