package com.luixtech.scheduler.repository;

import com.luixtech.scheduler.domain.AlertChannel;
import com.luixtech.scheduler.domain.enums.AlertChannelType;
import com.luixtech.scheduler.jooq.tables.records.AlertChannelRecord;
import lombok.RequiredArgsConstructor;
import org.jooq.DSLContext;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

import static com.luixtech.scheduler.jooq.Tables.ALERT_CHANNEL;
import static com.luixtech.scheduler.repository.JooqSupport.toInstant;
import static com.luixtech.scheduler.repository.JooqSupport.toOffsetDateTime;

@Repository
@RequiredArgsConstructor
public class AlertChannelRepository {

    private final DSLContext dsl;

    public Optional<AlertChannel> findById(String id) {
        return dsl.selectFrom(ALERT_CHANNEL)
                .where(ALERT_CHANNEL.ID.eq(id))
                .fetchOptional(this::toDomain);
    }

    public List<AlertChannel> findAllByOrderByNameAsc() {
        return dsl.selectFrom(ALERT_CHANNEL)
                .orderBy(ALERT_CHANNEL.NAME.asc())
                .fetch(this::toDomain);
    }

    public List<AlertChannel> findByEnabledTrueAndChannelType(AlertChannelType channelType) {
        return dsl.selectFrom(ALERT_CHANNEL)
                .where(ALERT_CHANNEL.ENABLED.isTrue()
                        .and(ALERT_CHANNEL.CHANNEL_TYPE.eq(channelType.name())))
                .fetch(this::toDomain);
    }

    public AlertChannel save(AlertChannel channel) {
        if (channel.getId() == null || channel.getId().isBlank() || channel.getCreatedAt() == null) {
            channel.prePersist();
        } else {
            channel.preUpdate();
        }
        dsl.insertInto(ALERT_CHANNEL)
                .set(ALERT_CHANNEL.ID, channel.getId())
                .set(ALERT_CHANNEL.NAME, channel.getName())
                .set(ALERT_CHANNEL.CHANNEL_TYPE, channel.getChannelType().name())
                .set(ALERT_CHANNEL.CONFIG_ENCRYPTED, channel.getConfigEncrypted())
                .set(ALERT_CHANNEL.ENABLED, channel.isEnabled())
                .set(ALERT_CHANNEL.FAIL_THRESHOLD, channel.getFailThreshold())
                .set(ALERT_CHANNEL.CREATED_AT, toOffsetDateTime(channel.getCreatedAt()))
                .set(ALERT_CHANNEL.UPDATED_AT, toOffsetDateTime(channel.getUpdatedAt()))
                .onConflict(ALERT_CHANNEL.ID)
                .doUpdate()
                .set(ALERT_CHANNEL.NAME, channel.getName())
                .set(ALERT_CHANNEL.CHANNEL_TYPE, channel.getChannelType().name())
                .set(ALERT_CHANNEL.CONFIG_ENCRYPTED, channel.getConfigEncrypted())
                .set(ALERT_CHANNEL.ENABLED, channel.isEnabled())
                .set(ALERT_CHANNEL.FAIL_THRESHOLD, channel.getFailThreshold())
                .set(ALERT_CHANNEL.UPDATED_AT, toOffsetDateTime(channel.getUpdatedAt()))
                .execute();
        return channel;
    }

    public void deleteById(String id) {
        dsl.deleteFrom(ALERT_CHANNEL)
                .where(ALERT_CHANNEL.ID.eq(id))
                .execute();
    }

    private AlertChannel toDomain(AlertChannelRecord r) {
        return AlertChannel.builder()
                .id(r.getId())
                .name(r.getName())
                .channelType(AlertChannelType.valueOf(r.getChannelType()))
                .configEncrypted(r.getConfigEncrypted())
                .enabled(Boolean.TRUE.equals(r.getEnabled()))
                .failThreshold(r.getFailThreshold() != null ? r.getFailThreshold() : 1)
                .createdAt(toInstant(r.getCreatedAt()))
                .updatedAt(toInstant(r.getUpdatedAt()))
                .build();
    }
}
