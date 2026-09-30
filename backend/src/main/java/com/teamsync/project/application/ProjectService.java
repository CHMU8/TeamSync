package com.teamsync.project.application;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.project.persistence.ProjectMapper;
import com.teamsync.project.persistence.ProjectRow;
import com.teamsync.project.persistence.SubsystemRow;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.api.PageResult;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.time.Instant;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;

@Service
public class ProjectService {
    private static final Set<String> ROLES = Set.of("PRODUCT", "DESIGN", "DEVELOPMENT", "TEST", "MANAGER");
    private static final Set<String> STATUSES = Set.of("PLANNING", "ACTIVE", "PAUSED", "COMPLETED");
    private final ProjectMapper projects;
    private final IdentityService identities;
    public ProjectService(ProjectMapper projects, IdentityService identities) {
        this.projects = projects; this.identities = identities;
    }
    @Transactional(readOnly = true)
    public PageResult<ProjectView> list(String userId, int page, int size) {
        identities.view(userId);
        return new PageResult<>(projects.listVisible(userId, size, (page - 1) * size).stream().map(ProjectView::from).toList(),
                projects.countVisible(userId), page, size);
    }
    @Transactional(readOnly = true)
    public List<ProjectTreeEntry> tree(String userId) {
        identities.view(userId);
        Set<String> creatable = new HashSet<>(projects.creatableParentIds(userId));
        return projects.treeVisible(userId).stream()
                .map(row -> new ProjectTreeEntry(ProjectView.from(row), creatable.contains(row.id()))).toList();
    }
    @Transactional(readOnly = true)
    public ProjectDetail detail(String userId, String projectId) {
        identities.view(userId);
        ProjectRow project = projects.findVisible(projectId, userId);
        if (project == null) throw BusinessException.notFound();
        return new ProjectDetail(ProjectView.from(project), projects.roles(projectId, userId));
    }
    @Transactional
    public ProjectDetail create(String userId, String parentId, String name, String description, Integer priority) {
        identities.serializePermissionChange();
        ProjectRow parent = null;
        if (parentId == null) identities.requirePlatformAdmin(userId);
        else parent = requireManager(userId, parentId, true);
        int initialPriority = priority == null ? 2 : priority;
        if (initialPriority < 0 || initialPriority > 3)
            throw new BusinessException(HttpStatus.BAD_REQUEST, "PRIORITY_INVALID", "项目优先级不正确");
        String normalizedName = name.trim();
        String baseKey = ProjectKeys.initials(normalizedName);
        String projectKey = baseKey;
        for (int sequence = 2; projects.countKey(projectKey) != 0; sequence++)
            projectKey = ProjectKeys.candidate(baseKey, sequence);
        Instant now = Instant.now();
        ProjectRow project = new ProjectRow(UUID.randomUUID().toString(), parentId, projectKey,
                normalizedName, description == null ? "" : description.trim(), initialPriority, "PLANNING", userId,
                null, now, 0);
        projects.insert(project);
        if (parent == null) {
            projects.addMember(project.id(), userId, now);
            projects.addRole(project.id(), userId, "MANAGER");
        } else {
            for (var member : projects.members(parentId)) {
                if (!member.enabled()) continue;
                projects.addMember(project.id(), member.id(), now);
                for (String role : projects.roles(parentId, member.id()))
                    projects.addRole(project.id(), member.id(), role);
            }
        }
        projects.recordCreated(UUID.randomUUID().toString(), project.id(), userId, now);
        return detail(userId, project.id());
    }
    @Transactional
    public ProjectDetail update(String actorId, String projectId, String name, String description, int priority,
            String status, String ownerId, LocalDate targetDate, long revision) {
        identities.serializePermissionChange();
        ProjectRow project = requireManager(actorId, projectId, true);
        requireRevision(project, revision);
        if (!STATUSES.contains(status)) throw new BusinessException(HttpStatus.BAD_REQUEST, "STATUS_INVALID", "项目状态不正确");
        if (projects.countMember(projectId, ownerId) == 0 || !identities.isEnabledAccount(ownerId))
            throw conflict("项目负责人必须是可用的项目成员");
        if (projects.updateProject(projectId, name.trim(), description == null ? "" : description.trim(), priority,
                status, ownerId, targetDate, revision) != 1)
            throw stale();
        audit(projectId, actorId, "PROJECT_UPDATED", projectId);
        return detail(actorId, projectId);
    }
    @Transactional
    public ProjectDetail archive(String actorId, String projectId, long revision) {
        ProjectRow project = requireManager(actorId, projectId, true);
        requireRevision(project, revision);
        if (projects.countActiveChildren(projectId) > 0) throw conflict("请先归档当前项目下的子项目");
        if (projects.archiveProject(projectId, revision) != 1) throw conflict("项目已归档或状态已变化");
        projects.cancelProjectTodos(projectId);
        audit(projectId, actorId, "PROJECT_ARCHIVED", projectId);
        return detail(actorId, projectId);
    }
    @Transactional
    public ProjectDetail restore(String actorId, String projectId, long revision) {
        ProjectRow project = requireManager(actorId, projectId, false);
        requireRevision(project, revision);
        if (project.parentId() != null && projects.lockProject(project.parentId()).status().equals("ARCHIVED"))
            throw conflict("请先恢复上级项目");
        if (projects.restoreProject(projectId, revision) != 1) throw conflict("项目尚未归档或状态已变化");
        audit(projectId, actorId, "PROJECT_RESTORED", projectId);
        return detail(actorId, projectId);
    }
    @Transactional(readOnly = true)
    public List<ProjectMember> members(String actorId, String projectId) {
        detail(actorId, projectId);
        return projects.members(projectId).stream().map(m -> new ProjectMember(m.id(), m.username(), m.displayName(),
                m.enabled(), projects.roles(projectId, m.id()))).toList();
    }
    @Transactional
    public List<IdentityService.AccountOption> candidates(String actorId, String projectId, String query) {
        requireManager(actorId, projectId, false);
        return identities.searchEnabled(query).stream().filter(a -> projects.countMember(projectId, a.id()) == 0).toList();
    }
    @Transactional
    public ProjectMember addMember(String actorId, String projectId, String userId, List<String> requestedRoles) {
        identities.serializePermissionChange();
        requireManager(actorId, projectId, true);
        List<String> roles = validatedRoles(requestedRoles);
        if (!identities.isEnabledAccount(userId)) throw BusinessException.notFound();
        if (projects.countMember(projectId, userId) != 0) throw conflict("此成员已在项目中");
        projects.addMember(projectId, userId, Instant.now());
        roles.forEach(role -> projects.addRole(projectId, userId, role));
        audit(projectId, actorId, "PROJECT_MEMBER_ADDED", userId);
        return members(actorId, projectId).stream().filter(m -> m.id().equals(userId)).findFirst().orElseThrow();
    }
    @Transactional
    public ProjectMember setMemberRoles(String actorId, String projectId, String userId, List<String> requestedRoles) {
        identities.serializePermissionChange();
        requireManager(actorId, projectId, true);
        List<String> roles = validatedRoles(requestedRoles);
        if (projects.countMember(projectId, userId) == 0) throw BusinessException.notFound();
        List<String> previous = projects.roles(projectId, userId);
        if (previous.contains("MANAGER") && !roles.contains("MANAGER") && projects.countEnabledManagers(projectId) <= 1)
            throw conflict("项目必须保留至少一名可用的经理");
        if (roles.contains("MANAGER") && !identities.isEnabledAccount(userId)) throw conflict("停用账号不能担任项目经理");
        projects.removeRoles(projectId, userId);
        roles.forEach(role -> projects.addRole(projectId, userId, role));
        audit(projectId, actorId, "PROJECT_MEMBER_ROLES_CHANGED", userId);
        return members(actorId, projectId).stream().filter(m -> m.id().equals(userId)).findFirst().orElseThrow();
    }
    @Transactional
    public void removeMember(String actorId, String projectId, String userId) {
        identities.serializePermissionChange();
        ProjectRow project = requireManager(actorId, projectId, true);
        if (projects.countMember(projectId, userId) == 0) throw BusinessException.notFound();
        if (project.ownerId().equals(userId)) throw conflict("请先转交项目负责人，再移出该成员");
        if (projects.roles(projectId, userId).contains("MANAGER") && projects.countEnabledManagers(projectId) <= 1)
            throw conflict("项目必须保留至少一名可用的经理");
        if (projects.countActiveWorkAssignments(projectId, userId) > 0)
            throw conflict("请先转交其负责或待验收的工作项，再移出成员");
        projects.removeSubsystemGrantsForMember(projectId, userId);
        projects.cancelMemberTodos(projectId, userId);
        projects.clearSubsystemOwner(projectId, userId);
        projects.removeRoles(projectId, userId);
        projects.removeMember(projectId, userId);
        audit(projectId, actorId, "PROJECT_MEMBER_REMOVED", userId);
    }
    @Transactional(readOnly = true)
    public List<SubsystemView> visibleSubsystems(String actorId, String projectId) {
        detail(actorId, projectId);
        return projects.visibleSubsystems(projectId, actorId).stream().map(SubsystemView::from).toList();
    }
    @Transactional(readOnly = true)
    public SubsystemView visibleSubsystem(String actorId, String projectId, String subsystemId) {
        detail(actorId, projectId);
        SubsystemRow subsystem = projects.visibleSubsystem(projectId, subsystemId, actorId);
        if (subsystem == null) throw BusinessException.notFound();
        return SubsystemView.from(subsystem);
    }
    @Transactional(readOnly = true)
    public ProjectDetail requireDocumentScope(String actorId, String projectId, String subsystemId, boolean writable) {
        ProjectDetail project = detail(actorId, projectId);
        if (subsystemId != null) visibleSubsystem(actorId, projectId, subsystemId);
        if (writable && project.project().status().equals("ARCHIVED")) throw conflict("归档项目只读，请先恢复项目");
        return project;
    }
    @Transactional(readOnly = true)
    public ProjectDetail requireResourceScope(String actorId, String projectId, String subsystemId, boolean writable) {
        return requireDocumentScope(actorId, projectId, subsystemId, writable);
    }
    @Transactional(readOnly = true)
    public List<ProjectMember> activeScopeMembers(String actorId, String projectId, String subsystemId) {
        requireDocumentScope(actorId, projectId, subsystemId, false);
        return members(actorId, projectId).stream().filter(ProjectMember::enabled)
                .filter(m -> subsystemId == null || projects.visibleSubsystem(projectId, subsystemId, m.id()) != null).toList();
    }
    @Transactional
    public List<SubsystemSettings> managedSubsystems(String actorId, String projectId) {
        requireManager(actorId, projectId, false);
        return projects.allSubsystems(projectId).stream().map(s -> new SubsystemSettings(
                SubsystemView.from(s), projects.subsystemGrants(projectId, s.id()))).toList();
    }
    @Transactional
    public SubsystemSettings createSubsystem(String actorId, String projectId, String name, String description,
            String ownerId, boolean restricted, List<String> memberIds) {
        identities.serializePermissionChange();
        requireManager(actorId, projectId, true);
        List<String> grants = validateSubsystemMembers(projectId, ownerId, restricted, memberIds);
        SubsystemRow subsystem = new SubsystemRow(UUID.randomUUID().toString(), projectId, name.trim(),
                description == null ? "" : description.trim(), ownerId, restricted);
        projects.insertSubsystem(subsystem);
        grants.forEach(id -> projects.addSubsystemGrant(projectId, subsystem.id(), id));
        audit(projectId, actorId, "SUBSYSTEM_CREATED", subsystem.id());
        return new SubsystemSettings(SubsystemView.from(subsystem), grants);
    }
    @Transactional
    public SubsystemSettings updateSubsystem(String actorId, String projectId, String subsystemId,
            String name, String description, String ownerId, boolean restricted, List<String> memberIds) {
        identities.serializePermissionChange();
        requireManager(actorId, projectId, true);
        if (projects.findSubsystem(projectId, subsystemId) == null) throw BusinessException.notFound();
        List<String> grants = validateSubsystemMembers(projectId, ownerId, restricted, memberIds);
        SubsystemRow subsystem = new SubsystemRow(subsystemId, projectId, name.trim(),
                description == null ? "" : description.trim(), ownerId, restricted);
        projects.updateSubsystem(subsystem);
        projects.clearSubsystemGrants(projectId, subsystemId);
        grants.forEach(id -> projects.addSubsystemGrant(projectId, subsystemId, id));
        if (restricted) for (var member : projects.members(projectId)) {
            if (!grants.contains(member.id())) {
                if (projects.countActiveSubsystemAssignments(projectId, subsystemId, member.id()) > 0)
                    throw conflict("请先转交该成员在子系统内负责或待验收的工作项，再收回授权");
                projects.cancelSubsystemTodos(projectId, subsystemId, member.id());
            }
        }
        audit(projectId, actorId, "SUBSYSTEM_UPDATED", subsystemId);
        return new SubsystemSettings(SubsystemView.from(subsystem), grants);
    }
    private List<String> validateSubsystemMembers(String projectId, String ownerId, boolean restricted, List<String> memberIds) {
        if (ownerId != null && !ownerId.isBlank() && (projects.countMember(projectId, ownerId) == 0 || !identities.isEnabledAccount(ownerId)))
            throw conflict("子系统负责人必须是可用的项目成员");
        if (!restricted) return List.of();
        List<String> grants = new ArrayList<>(new LinkedHashSet<>(memberIds == null ? List.of() : memberIds));
        if (grants.isEmpty()) throw conflict("受限子系统至少需要授权一名成员");
        if (ownerId != null && !ownerId.isBlank() && !grants.contains(ownerId))
            throw conflict("子系统负责人也必须在授权成员中");
        for (String id : grants) {
            if (projects.countMember(projectId, id) == 0 || !identities.isEnabledAccount(id))
                throw conflict("授权成员必须是可用的项目成员");
        }
        return grants;
    }
    private ProjectRow requireManager(String actorId, String projectId, boolean writable) {
        identities.view(actorId);
        ProjectRow project = projects.lockProject(projectId);
        if (project == null || projects.findVisible(projectId, actorId) == null) throw BusinessException.notFound();
        if (!projects.roles(projectId, actorId).contains("MANAGER"))
            throw new BusinessException(HttpStatus.FORBIDDEN, "PROJECT_MANAGER_REQUIRED", "需要此项目的经理权限");
        if (writable && project.status().equals("ARCHIVED")) throw conflict("归档项目只读，请先恢复项目");
        return project;
    }
    private static List<String> validatedRoles(List<String> roles) {
        if (roles == null || roles.isEmpty() || roles.size() > ROLES.size() || roles.stream().anyMatch(r -> !ROLES.contains(r)))
            throw new BusinessException(HttpStatus.BAD_REQUEST, "ROLES_INVALID", "请至少选择一个有效项目角色");
        List<String> unique = new ArrayList<>(new LinkedHashSet<>(roles));
        if (unique.size() != roles.size()) throw new BusinessException(HttpStatus.BAD_REQUEST, "ROLES_INVALID", "项目角色不能重复");
        return unique;
    }
    private void audit(String projectId, String actorId, String action, String targetId) {
        projects.audit(UUID.randomUUID().toString(), projectId, actorId, action, targetId, Instant.now());
    }
    private static void requireRevision(ProjectRow project, long revision) {
        if (project.revision() != revision) throw stale();
    }
    private static BusinessException stale() { return new BusinessException(HttpStatus.CONFLICT, "STALE_PROJECT", "项目信息已变化，请刷新后重试"); }
    private static BusinessException conflict(String message) { return new BusinessException(HttpStatus.CONFLICT, "PROJECT_CONFLICT", message); }
    public record ProjectDetail(ProjectView project, List<String> roles) {}
    public record ProjectTreeEntry(ProjectView project, boolean canCreateChild) {}
    public record ProjectMember(String id, String username, String displayName, boolean enabled, List<String> roles) {}
    public record SubsystemView(String id, String projectId, String name, String description, String ownerId,
                                boolean restricted) {
        static SubsystemView from(SubsystemRow row) {
            return new SubsystemView(row.id(), row.projectId(), row.name(), row.description(), row.ownerId(), row.restricted());
        }
    }
    public record SubsystemSettings(SubsystemView subsystem, List<String> memberIds) {}
}
