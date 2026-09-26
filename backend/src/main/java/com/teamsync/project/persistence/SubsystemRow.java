package com.teamsync.project.persistence;

public record SubsystemRow(String id, String projectId, String name, String description,
                           String ownerId, boolean restricted) {}
