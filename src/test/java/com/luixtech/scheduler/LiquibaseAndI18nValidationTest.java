package com.luixtech.scheduler;

import liquibase.changelog.ChangeLogParameters;
import liquibase.changelog.DatabaseChangeLog;
import liquibase.parser.ChangeLogParser;
import liquibase.parser.ChangeLogParserFactory;
import liquibase.resource.ClassLoaderResourceAccessor;
import org.junit.jupiter.api.Test;

import java.io.InputStream;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.Properties;

import static org.assertj.core.api.Assertions.assertThat;

class LiquibaseAndI18nValidationTest {

    @Test
    void liquibaseMasterChangelogParsesCleanly() throws Exception {
        ClassLoaderResourceAccessor accessor = new ClassLoaderResourceAccessor();
        ChangeLogParser parser = ChangeLogParserFactory.getInstance()
                .getParser("config/liquibase/master.xml", accessor);
        DatabaseChangeLog changeLog = parser.parse("config/liquibase/master.xml", new ChangeLogParameters(), accessor);
        assertThat(changeLog.getChangeSets()).hasSize(13);
    }

    @Test
    void englishMessageBundleLoadsCleanly() throws Exception {
        Properties en = loadProperties("i18n/messages.properties");
        assertThat(en.stringPropertyNames()).isNotEmpty();
    }

    private Properties loadProperties(String resourcePath) throws Exception {
        Properties props = new Properties();
        try (InputStream is = getClass().getClassLoader().getResourceAsStream(resourcePath)) {
            assertThat(is).as("Resource %s should exist", resourcePath).isNotNull();
            try (InputStreamReader reader = new InputStreamReader(is, StandardCharsets.UTF_8)) {
                props.load(reader);
            }
        }
        return props;
    }
}
