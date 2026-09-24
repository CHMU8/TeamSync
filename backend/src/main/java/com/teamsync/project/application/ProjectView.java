package com.teamsync.project.application;

import com.teamsync.project.persistence.ProjectRow;
import java.time.Instant;

public record ProjectView(String id, String projectKey, String name, String description,
                          int priority, String status, String ownerId, Instant createdAt, long revision) {
    static ProjectView from(ProjectRow row) {
        return new ProjectView(row.id(), row.projectKey(), row.name(), row.description(), row.priority(),
                row.status(), row.ownerId(), row.createdAt(), row.revision());
    }
}
