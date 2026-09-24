package com.teamsync.identity.application;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationRunner;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;

@Configuration
public class BootstrapConfiguration {
    @Bean
    @ConditionalOnProperty(name = "teamsync.bootstrap.enabled", havingValue = "true")
    ApplicationRunner bootstrapAccount(IdentityService identities,
            @Value("${teamsync.bootstrap.username}") String username,
            @Value("${teamsync.bootstrap.password}") String password,
            @Value("${teamsync.bootstrap.display-name}") String displayName) {
        return args -> identities.bootstrap(username, password, displayName);
    }
}
