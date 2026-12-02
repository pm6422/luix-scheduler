package com.luixtech.scheduler.repository;

import com.luixtech.boot.account.LuixAppUser;
import com.luixtech.boot.account.LuixAppUserRepository;
import com.luixtech.scheduler.domain.AlertChannel;
import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.JobDefinition;
import com.luixtech.scheduler.domain.JobExecution;
import com.luixtech.scheduler.domain.PageResult;
import com.luixtech.scheduler.domain.enums.AlertChannelType;
import com.luixtech.scheduler.domain.enums.AuthType;
import com.luixtech.scheduler.domain.enums.ConcurrencyPolicy;
import com.luixtech.scheduler.domain.enums.ExecutionMode;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.domain.enums.ExecutorType;
import com.luixtech.scheduler.domain.enums.ScheduleType;
import com.luixtech.scheduler.domain.enums.TriggerType;
import liquibase.integration.spring.SpringLiquibase;
import org.jooq.DSLContext;
import org.jooq.SQLDialect;
import org.jooq.impl.DSL;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.springframework.core.io.DefaultResourceLoader;
import org.springframework.jdbc.core.simple.JdbcClient;
import org.springframework.jdbc.datasource.DriverManagerDataSource;
import org.testcontainers.postgresql.PostgreSQLContainer;

import java.time.Instant;
import java.time.temporal.ChronoUnit;
import java.util.List;
import java.util.Set;

import static com.luixtech.scheduler.jooq.Tables.ALERT_CHANNEL;
import static com.luixtech.scheduler.jooq.Tables.AUTH_CREDENTIAL;
import static com.luixtech.scheduler.jooq.Tables.JOB_DEFINITION;
import static com.luixtech.scheduler.jooq.Tables.JOB_EXECUTION;
import static org.assertj.core.api.Assertions.assertThat;

class JooqRepositoriesPostgresTest {

    private static PostgreSQLContainer postgres;
    private static DSLContext dsl;
    private static JdbcClient jdbcClient;

    private static AlertChannelRepository alertChannelRepository;
    private static LuixAppUserRepository appUserRepository;
    private static AuthCredentialRepository authCredentialRepository;
    private static JobDefinitionRepository jobDefinitionRepository;
    private static JobExecutionRepository jobExecutionRepository;

    @BeforeAll
    static void startPostgres() throws Exception {
        postgres = new PostgreSQLContainer("postgres:16-alpine");
        postgres.start();

        DriverManagerDataSource dataSource = new DriverManagerDataSource(
                postgres.getJdbcUrl(),
                postgres.getUsername(),
                postgres.getPassword()
        );

        SpringLiquibase liquibase = new SpringLiquibase();
        liquibase.setDataSource(dataSource);
        liquibase.setChangeLog("classpath:config/liquibase/master.xml");
        liquibase.setResourceLoader(new DefaultResourceLoader());
        liquibase.afterPropertiesSet();

        dsl = DSL.using(dataSource, SQLDialect.POSTGRES);
        jdbcClient = JdbcClient.create(dataSource);
        alertChannelRepository = new AlertChannelRepository(dsl);
        appUserRepository = new LuixAppUserRepository(jdbcClient);
        authCredentialRepository = new AuthCredentialRepository(dsl);
        jobDefinitionRepository = new JobDefinitionRepository(dsl);
        jobExecutionRepository = new JobExecutionRepository(dsl);
    }

    @AfterAll
    static void stopPostgres() {
        if (postgres != null) {
            postgres.stop();
        }
    }

    @BeforeEach
    void cleanTables() {
        dsl.deleteFrom(JOB_EXECUTION).execute();
        dsl.deleteFrom(JOB_DEFINITION).execute();
        dsl.deleteFrom(AUTH_CREDENTIAL).execute();
        dsl.deleteFrom(ALERT_CHANNEL).execute();
        jdbcClient.sql("DELETE FROM app_user").update();
    }

    @Test
    void alertChannelCrudAndQueriesWorkAgainstPostgres() {
        AlertChannel saved = alertChannelRepository.save(AlertChannel.builder()
                .name("ops-ntfy")
                .channelType(AlertChannelType.NTFY)
                .configEncrypted("enc-1")
                .enabled(true)
                .failThreshold(2)
                .build());
        alertChannelRepository.save(AlertChannel.builder()
                .name("alpha-disabled")
                .channelType(AlertChannelType.NTFY)
                .configEncrypted("enc-2")
                .enabled(false)
                .failThreshold(1)
                .build());

        assertThat(alertChannelRepository.findById(saved.getId())).isPresent();
        assertThat(alertChannelRepository.findAllByOrderByNameAsc())
                .extracting(c -> c.getName())
                .containsExactly("alpha-disabled", "ops-ntfy");
        assertThat(alertChannelRepository.findByEnabledTrueAndChannelType(AlertChannelType.NTFY))
                .extracting(c -> c.getName())
                .containsExactly("ops-ntfy");

        Instant originalCreatedAt = alertChannelRepository.findById(saved.getId()).orElseThrow().getCreatedAt();
        saved.setFailThreshold(5);
        saved.setCreatedAt(originalCreatedAt.plusSeconds(3600));
        alertChannelRepository.save(saved);

        AlertChannel updated = alertChannelRepository.findById(saved.getId()).orElseThrow();
        assertThat(updated.getFailThreshold()).isEqualTo(5);
        assertThat(updated.getCreatedAt()).isEqualTo(originalCreatedAt);

        alertChannelRepository.deleteById(saved.getId());
        assertThat(alertChannelRepository.findById(saved.getId())).isEmpty();
    }

    @Test
    void appUserCrudIgnoreCaseAndCountsWorkAgainstPostgres() {
        LuixAppUser admin = new LuixAppUser();
        admin.setOidcSub("sub-admin");
        admin.setEmail("Admin@Example.com");
        admin.setDisplayName("Admin");
        admin.setRoles(Set.of("ROLE_ADMIN"));
        admin.setEnabled(true);
        admin.setTimeZoneId("Asia/Shanghai");
        admin.setTimeFormatId("24H");
        admin.setLastLoginAt(Instant.now().truncatedTo(ChronoUnit.MILLIS));
        admin = appUserRepository.save(admin);

        LuixAppUser viewer = new LuixAppUser();
        viewer.setOidcSub("sub-viewer");
        viewer.setEmail("viewer@example.com");
        viewer.setDisplayName("Viewer");
        viewer.setRoles(Set.of("ROLE_VIEWER"));
        viewer.setEnabled(true);
        viewer = appUserRepository.save(viewer);

        assertThat(appUserRepository.count()).isEqualTo(2L);
        assertThat(appUserRepository.countEnabledByRole("ROLE_ADMIN")).isEqualTo(1L);
        assertThat(appUserRepository.findByOidcSub("sub-admin")).isPresent();
        assertThat(appUserRepository.findByEmailIgnoreCase("admin@example.com"))
                .isPresent()
                .get()
                .extracting(u -> u.getTimeZoneId(), u -> u.getTimeFormatId())
                .containsExactly("Asia/Shanghai", "24H");
        assertThat(appUserRepository.findAllOrderByCreatedAtAsc())
                .extracting(u -> u.getId())
                .containsExactly(admin.getId(), viewer.getId());

        appUserRepository.deleteById(viewer.getId());
        assertThat(appUserRepository.count()).isEqualTo(1L);
    }

    @Test
    void credentialJobJsonbAndExecutionPaginationWorkAgainstPostgres() {
        AuthCredential cred = authCredentialRepository.save(AuthCredential.builder()
                .name("svc-key")
                .authType(AuthType.API_KEY)
                .configEncrypted("enc-key")
                .description("desc")
                .build());
        assertThat(authCredentialRepository.existsByName("svc-key")).isTrue();
        assertThat(authCredentialRepository.existsByNameAndIdNot("svc-key", cred.getId())).isFalse();
        assertThat(authCredentialRepository.existsByNameAndIdNot("svc-key", "other-id")).isTrue();

        Instant now = Instant.now().truncatedTo(ChronoUnit.SECONDS);
        JobDefinition job1 = jobDefinitionRepository.save(JobDefinition.builder()
                .projectGroup("billing")
                .name("invoice-sync")
                .enabled(true)
                .scheduleType(ScheduleType.CRON)
                .cronExpr("0 0 9 * * *")
                .timezone("UTC")
                .executorType(ExecutorType.HTTP)
                .targetConfig("{\"url\":\"https://example.com/hook\",\"method\":\"POST\"}")
                .credentialId(cred.getId())
                .executionMode(ExecutionMode.SYNC)
                .concurrencyPolicy(ConcurrencyPolicy.FORBID)
                .nextRunAt(now.plusSeconds(120))
                .build());
        JobDefinition job2 = jobDefinitionRepository.save(JobDefinition.builder()
                .projectGroup("analytics")
                .name("daily-report")
                .enabled(false)
                .scheduleType(ScheduleType.FIXED_RATE)
                .intervalSec(300)
                .timezone("UTC")
                .executorType(ExecutorType.HTTP)
                .targetConfig("{\"url\":\"https://example.com/report\",\"method\":\"GET\"}")
                .executionMode(ExecutionMode.ASYNC_CALLBACK)
                .concurrencyPolicy(ConcurrencyPolicy.ALLOW)
                .build());

        assertThat(jobDefinitionRepository.count()).isEqualTo(2L);
        assertThat(jobDefinitionRepository.countByEnabledTrue()).isEqualTo(1L);
        assertThat(jobDefinitionRepository.countByCredentialId(cred.getId())).isEqualTo(1L);
        assertThat(jobDefinitionRepository.findDistinctProjectGroups()).containsExactly("analytics", "billing");
        assertThat(jobDefinitionRepository.findAllByOrderByProjectGroupAscNameAsc())
                .extracting(j -> j.getId())
                .containsExactly(job2.getId(), job1.getId());
        assertThat(jobDefinitionRepository.findTop5ByEnabledTrueAndNextRunAtIsNotNullOrderByNextRunAtAsc())
                .extracting(j -> j.getId())
                .containsExactly(job1.getId());
        assertThat(jobDefinitionRepository.findById(job1.getId()).orElseThrow().getTargetConfig())
                .contains("\"url\"")
                .contains("https://example.com/hook");

        JobExecution oldFailed = jobExecutionRepository.save(JobExecution.builder()
                .jobId(job1.getId())
                .triggerType(TriggerType.SCHEDULED)
                .status(ExecutionStatus.FAILED)
                .httpStatus(500)
                .errorMessage("boom")
                .startedAt(now.minus(40, ChronoUnit.DAYS))
                .finishedAt(now.minus(40, ChronoUnit.DAYS).plusSeconds(1))
                .durationMs(1000L)
                .build());
        JobExecution oldRunning = jobExecutionRepository.save(JobExecution.builder()
                .jobId(job1.getId())
                .triggerType(TriggerType.MANUAL)
                .status(ExecutionStatus.RUNNING)
                .callbackTokenHash("sha256-hash")
                .startedAt(now.minus(40, ChronoUnit.DAYS).plusSeconds(5))
                .build());
        JobExecution recentSuccess = jobExecutionRepository.save(JobExecution.builder()
                .jobId(job1.getId())
                .triggerType(TriggerType.SCHEDULED)
                .status(ExecutionStatus.SUCCEEDED)
                .httpStatus(200)
                .responseSnippet("{\"ok\":true}")
                .startedAt(now.minusSeconds(30))
                .finishedAt(now.minusSeconds(29))
                .durationMs(250L)
                .build());

        PageResult<JobExecution> page0 = jobExecutionRepository.findPage(job1.getId(), null, 0, 2);
        assertThat(page0.getTotalElements()).isEqualTo(3L);
        assertThat(page0.getTotalPages()).isEqualTo(2);
        assertThat(page0.hasPrevious()).isFalse();
        assertThat(page0.hasNext()).isTrue();
        assertThat(page0.getContent()).extracting(e -> e.getId())
                .containsExactly(recentSuccess.getId(), oldRunning.getId());

        assertThat(jobExecutionRepository.findPage(job1.getId(), ExecutionStatus.FAILED, 0, 10).getContent())
                .extracting(e -> e.getId())
                .containsExactly(oldFailed.getId());
        assertThat(jobExecutionRepository.findTop10ByStatusInOrderByStartedAtDesc(
                List.of(ExecutionStatus.FAILED, ExecutionStatus.TIMEOUT)))
                .extracting(e -> e.getId())
                .containsExactly(oldFailed.getId());
        assertThat(jobExecutionRepository.findByStatusAndCallbackTokenHashIsNotNull(ExecutionStatus.RUNNING))
                .extracting(e -> e.getId())
                .containsExactly(oldRunning.getId());
        assertThat(jobExecutionRepository.countByStatus(ExecutionStatus.RUNNING)).isEqualTo(1L);
        assertThat(jobExecutionRepository.countByStartedAtAfter(now.minus(1, ChronoUnit.DAYS))).isEqualTo(1L);
        assertThat(jobExecutionRepository.countByStatusAndStartedAtAfter(
                ExecutionStatus.SUCCEEDED, now.minus(1, ChronoUnit.DAYS))).isEqualTo(1L);
        assertThat(jobExecutionRepository.countByStatusInAndStartedAtAfter(
                List.of(ExecutionStatus.FAILED, ExecutionStatus.TIMEOUT), now.minus(1, ChronoUnit.DAYS))).isEqualTo(0L);

        int deleted = jobExecutionRepository.deleteOlderThanExcludingStatus(
                now.minus(30, ChronoUnit.DAYS), ExecutionStatus.RUNNING);
        assertThat(deleted).isEqualTo(1);
        assertThat(jobExecutionRepository.findById(oldFailed.getId())).isEmpty();
        assertThat(jobExecutionRepository.findById(oldRunning.getId())).isPresent();
        assertThat(jobExecutionRepository.findById(recentSuccess.getId())).isPresent();
    }
}
