package com.teamsync;

import com.teamsync.config.AttachmentStorageHealthIndicator;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.boot.health.contributor.Status;
import java.nio.file.Files;
import java.nio.file.Path;
import static org.assertj.core.api.Assertions.assertThat;

class AttachmentStorageHealthTest {
    @TempDir Path temporary;
    @Test void readyStorageIsWritableAndLeavesNoProbeFiles() throws Exception {
        Path directory = temporary.resolve("attachments");
        assertThat(new AttachmentStorageHealthIndicator(directory.toString()).health().getStatus()).isEqualTo(Status.UP);
        try (var paths = Files.list(directory)) { assertThat(paths.count()).isZero(); }
    }
    @Test void invalidStoragePreventsReadinessWithoutExposingItsPath() throws Exception {
        Path file = Files.writeString(temporary.resolve("not-a-directory"), "occupied");
        var health = new AttachmentStorageHealthIndicator(file.toString()).health();
        assertThat(health.getStatus()).isEqualTo(Status.DOWN);
        assertThat(health.getDetails()).isEmpty();
    }
}
