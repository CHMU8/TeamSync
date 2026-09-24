package com.teamsync;

import org.springframework.boot.SpringApplication;
import org.springframework.boot.WebApplicationType;
import java.util.Arrays;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.context.properties.ConfigurationPropertiesScan;

@SpringBootApplication
@ConfigurationPropertiesScan
public class TeamSyncApplication {
    public static void main(String[] args) {
        boolean migrationOnly = Arrays.asList(args).contains("--teamsync.migration-only=true");
        boolean bootstrapOnly = Arrays.asList(args).contains("--teamsync.bootstrap-only=true");
        boolean developmentOnly = Arrays.asList(args).contains("--teamsync.dev-accounts-only=true");
        if (migrationOnly || bootstrapOnly || developmentOnly) {
            SpringApplication app = new SpringApplication(TeamSyncApplication.class);
            if (migrationOnly) app.setAdditionalProfiles("migrate");
            app.setWebApplicationType(WebApplicationType.NONE);
            try (var context = app.run(args)) {
                // Explicit maintenance commands exit without starting an application server.
            }
        } else {
            SpringApplication.run(TeamSyncApplication.class, args);
        }
    }
}
