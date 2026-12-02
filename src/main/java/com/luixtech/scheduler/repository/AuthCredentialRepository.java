package com.luixtech.scheduler.repository;

import com.luixtech.scheduler.domain.AuthCredential;
import com.luixtech.scheduler.domain.enums.AuthType;
import com.luixtech.scheduler.jooq.tables.records.AuthCredentialRecord;
import lombok.RequiredArgsConstructor;
import org.jooq.DSLContext;
import org.springframework.stereotype.Repository;

import java.util.List;
import java.util.Optional;

import static com.luixtech.scheduler.jooq.Tables.AUTH_CREDENTIAL;
import static com.luixtech.scheduler.repository.JooqSupport.toInstant;
import static com.luixtech.scheduler.repository.JooqSupport.toOffsetDateTime;

@Repository
@RequiredArgsConstructor
public class AuthCredentialRepository {

    private final DSLContext dsl;

    public Optional<AuthCredential> findById(String id) {
        return dsl.selectFrom(AUTH_CREDENTIAL)
                .where(AUTH_CREDENTIAL.ID.eq(id))
                .fetchOptional(this::toDomain);
    }

    public List<AuthCredential> findAll() {
        return dsl.selectFrom(AUTH_CREDENTIAL)
                .fetch(this::toDomain);
    }

    public List<AuthCredential> findAllByOrderByNameAsc() {
        return dsl.selectFrom(AUTH_CREDENTIAL)
                .orderBy(AUTH_CREDENTIAL.NAME.asc())
                .fetch(this::toDomain);
    }

    public boolean existsByName(String name) {
        return dsl.fetchExists(
                dsl.selectOne()
                        .from(AUTH_CREDENTIAL)
                        .where(AUTH_CREDENTIAL.NAME.eq(name)));
    }

    public boolean existsByNameAndIdNot(String name, String id) {
        return dsl.fetchExists(
                dsl.selectOne()
                        .from(AUTH_CREDENTIAL)
                        .where(AUTH_CREDENTIAL.NAME.eq(name)
                                .and(AUTH_CREDENTIAL.ID.ne(id))));
    }

    public AuthCredential save(AuthCredential credential) {
        if (credential.getId() == null || credential.getId().isBlank() || credential.getCreatedAt() == null) {
            credential.prePersist();
        } else {
            credential.preUpdate();
        }
        dsl.insertInto(AUTH_CREDENTIAL)
                .set(AUTH_CREDENTIAL.ID, credential.getId())
                .set(AUTH_CREDENTIAL.NAME, credential.getName())
                .set(AUTH_CREDENTIAL.AUTH_TYPE, credential.getAuthType().name())
                .set(AUTH_CREDENTIAL.CONFIG_ENCRYPTED, credential.getConfigEncrypted())
                .set(AUTH_CREDENTIAL.DESCRIPTION, credential.getDescription())
                .set(AUTH_CREDENTIAL.CREATED_AT, toOffsetDateTime(credential.getCreatedAt()))
                .set(AUTH_CREDENTIAL.UPDATED_AT, toOffsetDateTime(credential.getUpdatedAt()))
                .onConflict(AUTH_CREDENTIAL.ID)
                .doUpdate()
                .set(AUTH_CREDENTIAL.NAME, credential.getName())
                .set(AUTH_CREDENTIAL.AUTH_TYPE, credential.getAuthType().name())
                .set(AUTH_CREDENTIAL.CONFIG_ENCRYPTED, credential.getConfigEncrypted())
                .set(AUTH_CREDENTIAL.DESCRIPTION, credential.getDescription())
                .set(AUTH_CREDENTIAL.UPDATED_AT, toOffsetDateTime(credential.getUpdatedAt()))
                .execute();
        return credential;
    }

    public void deleteById(String id) {
        dsl.deleteFrom(AUTH_CREDENTIAL)
                .where(AUTH_CREDENTIAL.ID.eq(id))
                .execute();
    }

    private AuthCredential toDomain(AuthCredentialRecord r) {
        return AuthCredential.builder()
                .id(r.getId())
                .name(r.getName())
                .authType(AuthType.valueOf(r.getAuthType()))
                .configEncrypted(r.getConfigEncrypted())
                .description(r.getDescription())
                .createdAt(toInstant(r.getCreatedAt()))
                .updatedAt(toInstant(r.getUpdatedAt()))
                .build();
    }
}
