package com.teamsync.development;

import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.ApplicationRunner;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.env.Environment;
import org.springframework.core.env.Profiles;

@Configuration
public class DevelopmentConfiguration {
    @Bean
    @ConditionalOnProperty(name = "teamsync.dev-accounts-only", havingValue = "true")
    ApplicationRunner developmentAccountsRunner(Environment environment,
            ObjectProvider<DevelopmentAccounts> accounts,
            @Value("${teamsync.development.reset-accounts:false}") boolean reset) {
        return args -> {
            if (!environment.acceptsProfiles(Profiles.of("development"))) {
                throw new IllegalStateException("开发账号初始化必须显式启用 development profile");
            }
            boolean changed = accounts.getObject().initialize(reset);
            System.out.println(changed ? "开发账号已准备好，账号清单见 README。" : "开发账号已初始化，保留现有密码和项目成员设置。");
        };
    }
}
