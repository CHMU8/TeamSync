package com.teamsync.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.boot.health.contributor.Health;
import org.springframework.boot.health.contributor.HealthIndicator;
import org.springframework.stereotype.Component;
import java.nio.file.Files;
import java.nio.file.Path;

@Component("frontendAssets")
@ConditionalOnProperty(name = "teamsync.web.enabled", havingValue = "true")
public class FrontendAssetsHealthIndicator implements HealthIndicator {
    private final Path root;
    public FrontendAssetsHealthIndicator(@Value("${teamsync.web.directory}") String directory) {
        root = Path.of(directory).toAbsolutePath().normalize();
    }
    @Override public Health health() {
        return Files.isRegularFile(root.resolve("index.html")) && Files.isReadable(root.resolve("index.html"))
                && Files.isDirectory(root.resolve("assets")) ? Health.up().build() : Health.down().build();
    }
}
