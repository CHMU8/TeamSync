package com.teamsync.planning.application;

import com.teamsync.planning.persistence.ScheduleRepository;
import com.teamsync.project.application.ProjectService;
import com.teamsync.project.application.ProjectView;
import com.teamsync.shared.api.PageResult;
import com.teamsync.workitem.application.WorkService;
import com.teamsync.workitem.persistence.WorkRepository;
import com.teamsync.workitem.persistence.WorkRepository.WorkRow;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;

@Service
public class BoardService {
    private static final Set<String> TERMINAL = Set.of("DONE", "CLOSED", "CANCELLED", "WONT_FIX");
    private final ProjectService projects;
    private final WorkRepository work;
    private final WorkService workService;
    private final ScheduleRepository schedules;
    public BoardService(ProjectService projects, WorkRepository work, WorkService workService,
            ScheduleRepository schedules) {
        this.projects = projects; this.work = work; this.workService = workService; this.schedules = schedules;
    }
    public record PortfolioCard(ProjectView project, String ownerName, boolean canManage,
            int completedLeafTasks, int effectiveLeafTasks, int openBugs, int blockedItems,
            int overdueItems, boolean scheduled) {}
    public record BoardCard(String id, String itemKey, String type, String title, String status,
            String column, int priority, String severity, String subsystemId, String ownerId,
            String targetVersion, LocalDate targetDate, boolean blocked, long revision,
            List<String> allowedTransitions) {}
    public record TaskBoard(String projectId, String projectKey, String projectName,
            List<BoardCard> backlog, List<BoardCard> inProgress, List<BoardCard> review,
            List<BoardCard> done, int openBugs, int blockedItems, int overdueItems) {}

    @Transactional(readOnly = true)
    public PageResult<PortfolioCard> portfolio(String actorId, int page, int size) {
        var visible = projects.list(actorId, page, size);
        List<PortfolioCard> result = new ArrayList<>();
        LocalDate today = LocalDate.now();
        for (ProjectView project : visible.items()) {
            var roles = projects.detail(actorId, project.id()).roles();
            var members = projects.members(actorId, project.id());
            String ownerName = members.stream().filter(m -> m.id().equals(project.ownerId()))
                    .map(ProjectService.ProjectMember::displayName).findFirst().orElse("未指定");
            List<WorkRow> items = work.visibleAll(project.id(), actorId);
            Set<String> parents = items.stream().filter(child -> child.parentId() != null
                            && !Set.of("CANCELLED", "WONT_FIX").contains(child.status()))
                    .map(WorkRow::parentId).collect(java.util.stream.Collectors.toSet());
            int leaves = 0, completed = 0, bugs = 0, blocked = 0, overdue = 0;
            for (WorkRow item : items) {
                if (item.type().equals("TASK") && !item.status().equals("CANCELLED")
                        && !parents.contains(item.id())) {
                    leaves++;
                    if (item.status().equals("DONE")) completed++;
                }
                if (item.type().equals("BUG") && !TERMINAL.contains(item.status())) bugs++;
                if (item.blocked() && !TERMINAL.contains(item.status())) blocked++;
                if (item.targetDate() != null && item.targetDate().isBefore(today)
                        && !TERMINAL.contains(item.status())) overdue++;
            }
            var plan = schedules.plan(project.id());
            result.add(new PortfolioCard(project, ownerName, roles.contains("MANAGER"), completed,
                    leaves, bugs, blocked, overdue, plan != null && plan.publishedVersion() > 0));
        }
        return new PageResult<>(result, visible.total(), page, size);
    }

    @Transactional(readOnly = true)
    public TaskBoard taskBoard(String actorId, String projectId, String type, String subsystemId,
            String ownerId, String targetVersion) {
        var project = projects.detail(actorId, projectId);
        List<BoardCard> backlog = new ArrayList<>(), inProgress = new ArrayList<>(),
                review = new ArrayList<>(), done = new ArrayList<>();
        int bugs = 0, blocked = 0, overdue = 0;
        LocalDate today = LocalDate.now();
        for (WorkRow row : work.visibleAll(projectId, actorId)) {
            if (type != null && !type.isBlank() && !type.equals(row.type())) continue;
            if (subsystemId != null && !subsystemId.isBlank()
                    && !(subsystemId.equals("PUBLIC") ? row.subsystemId() == null : subsystemId.equals(row.subsystemId())))
                continue;
            if (ownerId != null && !ownerId.isBlank() && !ownerId.equals(row.ownerId())) continue;
            if (targetVersion != null && !targetVersion.isBlank()
                    && !targetVersion.equals(row.targetVersion())) continue;
            String column = column(row.status());
            var card = new BoardCard(row.id(), row.itemKey(), row.type(), row.title(), row.status(), column,
                    row.priority(), row.severity(), row.subsystemId(), row.ownerId(), row.targetVersion(),
                    row.targetDate(), row.blocked(), row.revision(),
                    project.project().status().equals("ARCHIVED") ? List.of()
                            : workService.allowedTransitionsFor(actorId, row, project.roles()));
            switch (column) {
                case "BACKLOG" -> backlog.add(card);
                case "IN_PROGRESS" -> inProgress.add(card);
                case "REVIEW" -> review.add(card);
                default -> done.add(card);
            }
            if (row.type().equals("BUG") && !TERMINAL.contains(row.status())) bugs++;
            if (row.blocked() && !TERMINAL.contains(row.status())) blocked++;
            if (row.targetDate() != null && row.targetDate().isBefore(today)
                    && !TERMINAL.contains(row.status())) overdue++;
        }
        return new TaskBoard(projectId, project.project().projectKey(), project.project().name(),
                backlog, inProgress, review, done, bugs, blocked, overdue);
    }
    private static String column(String status) {
        return switch (status) {
            case "IN_PROGRESS", "FIXING" -> "IN_PROGRESS";
            case "IN_ACCEPTANCE", "VERIFYING" -> "REVIEW";
            case "DONE", "CLOSED", "CANCELLED", "WONT_FIX" -> "DONE";
            default -> "BACKLOG";
        };
    }
}
