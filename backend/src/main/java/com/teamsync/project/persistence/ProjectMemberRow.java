package com.teamsync.project.persistence;

import java.time.Instant;

public record ProjectMemberRow(String id, String username, String displayName, boolean enabled, Instant joinedAt) {}
