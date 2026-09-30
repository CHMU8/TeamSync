package com.teamsync.project.persistence;

import java.time.Instant;
import java.time.LocalDate;

public record ProjectRow(String id, String parentId, String projectKey, String name, String description,
                         int priority, String status, String ownerId, LocalDate targetDate,
                         Instant createdAt, long revision) {}
