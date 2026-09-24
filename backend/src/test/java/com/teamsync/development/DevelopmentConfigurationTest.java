package com.teamsync.development;

import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.support.StaticListableBeanFactory;
import org.springframework.boot.DefaultApplicationArguments;
import org.springframework.mock.env.MockEnvironment;
import java.util.Map;
import static org.assertj.core.api.Assertions.*;
import static org.mockito.Mockito.*;

class DevelopmentConfigurationTest {
    @Test void explicitMaintenanceFlagStillRequiresDevelopmentProfile() throws Exception {
        DevelopmentAccounts accounts = mock(DevelopmentAccounts.class);
        var provider = new StaticListableBeanFactory(Map.of("accounts", accounts)).getBeanProvider(DevelopmentAccounts.class);
        var environment = new MockEnvironment();
        environment.setActiveProfiles("postgresql", "production");
        var runner = new DevelopmentConfiguration().developmentAccountsRunner(environment, provider, false);
        assertThatThrownBy(() -> runner.run(new DefaultApplicationArguments())).isInstanceOf(IllegalStateException.class);
        verifyNoInteractions(accounts);
        environment.setActiveProfiles("postgresql", "development");
        runner.run(new DefaultApplicationArguments());
        verify(accounts).initialize(false);
    }
}
