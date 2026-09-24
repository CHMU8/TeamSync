package com.teamsync.project.persistence;

import java.time.Instant;

public record ProjectRow(String id, String projectKey, String name, String description,
                         int priority, String status, String ownerId, Instant createdAt, long revision) {}
