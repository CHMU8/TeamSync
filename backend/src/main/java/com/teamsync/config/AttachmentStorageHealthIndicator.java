package com.teamsync.config;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.health.contributor.Health;
import org.springframework.boot.health.contributor.HealthIndicator;
import org.springframework.stereotype.Component;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;

@Component("attachmentStorage")
public class AttachmentStorageHealthIndicator implements HealthIndicator {
    private final Path directory;
    public AttachmentStorageHealthIndicator(@Value("${teamsync.files.directory}") String directory) {
        this.directory = Path.of(directory).toAbsolutePath().normalize();
    }
    @Override
    public Health health() {
        Path probe = null;
        try {
            if (Files.isSymbolicLink(directory)) return Health.down().build();
            Files.createDirectories(directory);
            probe = Files.createTempFile(directory, ".healthcheck-", ".tmp");
            Files.delete(probe);
            return Health.up().build();
        } catch (IOException | SecurityException exception) {
            return Health.down().build();
        } finally {
            if (probe != null) try { Files.deleteIfExists(probe); } catch (IOException ignored) { }
        }
    }
}
