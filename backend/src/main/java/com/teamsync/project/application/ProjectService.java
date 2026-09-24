package com.teamsync.project.application;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.project.persistence.ProjectMapper;
import com.teamsync.project.persistence.ProjectRow;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.api.PageResult;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.time.Instant;
import java.util.List;
import java.util.Locale;
import java.util.UUID;

@Service
public class ProjectService {
    private final ProjectMapper projects;
    private final IdentityService identities;
    public ProjectService(ProjectMapper projects, IdentityService identities) {
        this.projects = projects; this.identities = identities;
    }
    @Transactional(readOnly = true)
    public PageResult<ProjectView> list(String userId, int page, int size) {
        identities.view(userId);
        return new PageResult<>(projects.listVisible(userId, size, (page - 1) * size).stream().map(ProjectView::from).toList(), projects.countVisible(userId), page, size);
    }
    @Transactional(readOnly = true)
    public ProjectDetail detail(String userId, String projectId) {
        identities.view(userId);
        ProjectRow project = projects.findVisible(projectId, userId);
        if (project == null) throw BusinessException.notFound();
        return new ProjectDetail(ProjectView.from(project), projects.roles(projectId, userId));
    }
    @Transactional
    public ProjectDetail create(String userId, String projectKey, String name, String description, int priority) {
        identities.requirePlatformAdmin(userId);
        Instant now = Instant.now();
        ProjectRow project = new ProjectRow(UUID.randomUUID().toString(), projectKey.toUpperCase(Locale.ROOT),
                name.trim(), description == null ? "" : description.trim(), priority, "PLANNING", userId, now, 0);
        projects.insert(project);
        projects.addMember(project.id(), userId, now);
        projects.addRole(project.id(), userId, "MANAGER");
        projects.recordCreated(UUID.randomUUID().toString(), project.id(), userId, now);
        return new ProjectDetail(ProjectView.from(project), List.of("MANAGER"));
    }
    public record ProjectDetail(ProjectView project, List<String> roles) {}
}
