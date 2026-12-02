package com.luixtech.scheduler;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.context.properties.ConfigurationPropertiesScan;

@SpringBootApplication
@ConfigurationPropertiesScan
public class LuixSchedulerApplication {

    public static void main(String[] args) {
        SpringApplication.run(LuixSchedulerApplication.class, args);
    }
}
