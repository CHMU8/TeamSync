package com.teamsync.project.application;

import com.teamsync.project.persistence.ProjectRow;
import java.time.Instant;
import java.time.LocalDate;

public record ProjectView(String id, String parentId, String projectKey, String name, String description,
                          int priority, String status, String ownerId, LocalDate targetDate,
                          Instant createdAt, long revision) {
    static ProjectView from(ProjectRow row) {
        return new ProjectView(row.id(), row.parentId(), row.projectKey(), row.name(), row.description(), row.priority(),
                row.status(), row.ownerId(), row.targetDate(), row.createdAt(), row.revision());
    }
}
