package com.teamsync.planning.application;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.planning.persistence.ScheduleRepository;
import com.teamsync.planning.persistence.ScheduleRepository.Allocation;
import com.teamsync.planning.persistence.ScheduleRepository.CapacityDay;
import com.teamsync.planning.persistence.ScheduleRepository.Plan;
import com.teamsync.planning.persistence.ScheduleRepository.Settings;
import com.teamsync.project.application.ProjectService;
import com.teamsync.project.persistence.ProjectMapper;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.workitem.application.WorkService;
import com.teamsync.workitem.persistence.WorkRepository;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.math.BigDecimal;
import java.time.DayOfWeek;
import java.time.Instant;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;

@Service
public class ScheduleService {
    private static final Set<String> TERMINAL = Set.of("DONE", "CLOSED", "CANCELLED", "WONT_FIX");
    private final ScheduleRepository schedules;
    private final ProjectService projects;
    private final ProjectMapper projectMapper;
    private final WorkService work;
    private final WorkRepository workRepository;
    private final IdentityService identities;
    public ScheduleService(ScheduleRepository schedules, ProjectService projects, ProjectMapper projectMapper,
            WorkService work, WorkRepository workRepository, IdentityService identities) {
        this.schedules = schedules; this.projects = projects; this.projectMapper = projectMapper;
        this.work = work; this.workRepository = workRepository; this.identities = identities;
    }

    public record SettingsView(BigDecimal weekdayHours, BigDecimal weekendHours, long revision) {
        static SettingsView from(Settings row) { return new SettingsView(row.weekdayHours(), row.weekendHours(), row.revision()); }
    }
    public record AllocationView(String itemId, String itemKey, String title, String type, String status,
            String subsystemId, String ownerId, String userId, LocalDate workDate, BigDecimal hours) {
        static AllocationView from(ScheduleRepository.VisibleAllocation row) {
            return new AllocationView(row.itemId(), row.itemKey(), row.title(), row.type(), row.status(),
                    row.subsystemId(), row.ownerId(), row.userId(), row.workDate(), row.hours());
        }
    }
    public record WeekView(LocalDate weekStart, long draftRevision, int publishedVersion,
            boolean canManage, List<AllocationView> draft, List<AllocationView> published,
            List<ScheduleRepository.Version> history) {}
    public record CapacityView(String userId, String displayName, LocalDate workDate,
            BigDecimal baseHours, BigDecimal baseOverrideHours, BigDecimal leaveHours,
            BigDecimal reservedHours, BigDecimal availableHours,
            BigDecimal visibleProjectHours, BigDecimal otherHours, BigDecimal totalHours,
            boolean overloaded, Long revision) {}
    public record ConflictView(String code, String userId, String itemId, LocalDate workDate,
            BigDecimal plannedHours, BigDecimal availableHours) {}
    public record PublishResult(int version, List<ConflictView> conflicts, Instant publishedAt) {}
    public record DraftChange(long revision, String itemId, String userId, LocalDate workDate, BigDecimal hours) {}
    public record PublishChange(long revision, String reason, String conflictReason) {}
    public record CapacityChange(Long revision, BigDecimal baseHours, BigDecimal leaveHours,
            BigDecimal reservedHours) {}
    public record SettingsChange(long revision, BigDecimal weekdayHours, BigDecimal weekendHours) {}

    @Transactional(readOnly = true)
    public SettingsView settings(String actorId) {
        identities.view(actorId);
        return SettingsView.from(schedules.settings());
    }
    @Transactional
    public SettingsView updateSettings(String actorId, SettingsChange change) {
        identities.requirePlatformAdminForWrite(actorId);
        Settings current = schedules.lockSettings();
        if (current.revision() != change.revision()) throw stale();
        hours(change.weekdayHours(), false); hours(change.weekendHours(), false);
        if (schedules.updateSettings(change.weekdayHours(), change.weekendHours(), current.revision()) != 1) throw stale();
        return SettingsView.from(schedules.settings());
    }
    @Transactional(readOnly = true)
    public WeekView week(String actorId, String projectId, LocalDate weekStart) {
        var project = projects.detail(actorId, projectId);
        LocalDate from = weekStart(weekStart);
        LocalDate until = from.plusDays(7);
        boolean manager = project.roles().contains("MANAGER");
        Plan plan = schedules.plan(projectId);
        return new WeekView(from, manager ? (plan == null ? 0 : plan.draftRevision()) : -1,
                plan == null ? 0 : plan.publishedVersion(), manager,
                manager ? schedules.visibleDraft(projectId, actorId, from, until).stream().map(AllocationView::from).toList() : List.of(),
                schedules.visiblePublished(projectId, actorId, from, until).stream().map(AllocationView::from).toList(),
                manager ? schedules.versions(projectId) : List.of());
    }
    @Transactional
    public WeekView editDraft(String actorId, String projectId, DraftChange change) {
        identities.serializePermissionChange();
        requireManager(actorId, projectId, true);
        if (change.itemId() == null || change.userId() == null || change.workDate() == null)
            throw invalid("SCHEDULE_ENTRY_INVALID", "请选择工作项、成员和日期");
        hours(change.hours(), false);
        var item = work.requireReadable(actorId, projectId, change.itemId());
        if (change.hours().signum() > 0) validateAssignment(actorId, projectId, item, change.userId());
        projectMapper.lockProject(projectId);
        Plan plan = ensurePlan(projectId, actorId);
        if (plan.draftRevision() != change.revision()) throw stale();
        schedules.replaceDraftAllocation(projectId,
                new Allocation(change.itemId(), change.userId(), change.workDate(), change.hours()));
        if (schedules.touchDraft(projectId, plan.draftRevision(), actorId, Instant.now()) != 1) throw stale();
        return week(actorId, projectId, change.workDate().with(DayOfWeek.MONDAY));
    }
    @Transactional
    public CapacityView updateCapacity(String actorId, String projectId, String userId, LocalDate date,
            CapacityChange change) {
        identities.serializePermissionChange();
        requireManager(actorId, projectId, true);
        if (date == null) throw invalid("DATE_INVALID", "请选择日期");
        var member = projects.members(actorId, projectId).stream()
                .filter(m -> m.id().equals(userId) && m.enabled()).findFirst().orElseThrow(BusinessException::notFound);
        if (change.baseHours() != null) hours(change.baseHours(), false);
        hours(change.leaveHours(), false); hours(change.reservedHours(), false);
        schedules.lockSettings();
        CapacityDay current = schedules.capacityDay(userId, date);
        if (current == null) {
            if (change.revision() != null) throw stale();
            schedules.insertCapacityDay(userId, date, change.baseHours(), change.leaveHours(),
                    change.reservedHours(), actorId, Instant.now());
        } else {
            if (!Objects.equals(current.revision(), change.revision())) throw stale();
            if (schedules.updateCapacityDay(userId, date, change.baseHours(), change.leaveHours(),
                    change.reservedHours(), current.revision(), actorId, Instant.now()) != 1) throw stale();
        }
        return capacity(actorId, projectId, date.with(DayOfWeek.MONDAY)).stream()
                .filter(day -> day.userId().equals(member.id()) && day.workDate().equals(date)).findFirst().orElseThrow();
    }
    @Transactional(readOnly = true)
    public List<CapacityView> capacity(String actorId, String projectId, LocalDate weekStart) {
        requireManager(actorId, projectId, false);
        LocalDate from = weekStart(weekStart);
        LocalDate until = from.plusDays(7);
        var members = projects.members(actorId, projectId).stream().filter(ProjectService.ProjectMember::enabled).toList();
        var days = schedules.capacityDays(members.stream().map(ProjectService.ProjectMember::id).toList(), from, until);
        Map<String, CapacityDay> overrides = new HashMap<>();
        for (CapacityDay day : days) overrides.put(day.userId() + ":" + day.workDate(), day);
        Map<String, BigDecimal> visible = new HashMap<>();
        for (var row : schedules.visiblePublished(projectId, actorId, from, until))
            visible.merge(row.userId() + ":" + row.workDate(), row.hours(), BigDecimal::add);
        Settings settings = schedules.settings();
        List<CapacityView> result = new ArrayList<>();
        for (var member : members) for (LocalDate date = from; date.isBefore(until); date = date.plusDays(1)) {
            CapacityDay override = overrides.get(member.id() + ":" + date);
            BigDecimal base = override != null && override.baseHours() != null ? override.baseHours() : defaultHours(settings, date);
            BigDecimal leave = override == null ? BigDecimal.ZERO : override.leaveHours();
            BigDecimal reserved = override == null ? BigDecimal.ZERO : override.reservedHours();
            BigDecimal available = base.subtract(leave).subtract(reserved).max(BigDecimal.ZERO);
            BigDecimal total = schedules.totalPublishedHours(member.id(), date);
            BigDecimal projectVisible = visible.getOrDefault(member.id() + ":" + date, BigDecimal.ZERO);
            BigDecimal other = total.subtract(projectVisible).max(BigDecimal.ZERO);
            result.add(new CapacityView(member.id(), member.displayName(), date, base,
                    override == null ? null : override.baseHours(), leave, reserved,
                    available, projectVisible, other, total, total.compareTo(available) > 0,
                    override == null ? null : override.revision()));
        }
        return result;
    }
    @Transactional
    public PublishResult publish(String actorId, String projectId, PublishChange change) {
        identities.serializePermissionChange();
        requireManager(actorId, projectId, true);
        Settings settings = schedules.lockSettings();
        projectMapper.lockProject(projectId);
        Plan plan = schedules.plan(projectId);
        if (plan == null || plan.draftRevision() != change.revision()) throw stale();
        List<Allocation> draft = schedules.draft(projectId);
        if (draft.isEmpty() && plan.publishedVersion() == 0)
            throw invalid("PLAN_EMPTY", "请先编制至少一条任务排期");
        String reason = trim(change.reason(), 2000);
        if (plan.publishedVersion() > 0 && reason.isBlank())
            throw invalid("REASON_REQUIRED", "调整已发布排期须填写变更原因");
        if (new HashSet<>(draft).equals(new HashSet<>(schedules.currentPublished(projectId))))
            throw invalid("PLAN_UNCHANGED", "草案与已发布计划相同");
        for (Allocation entry : draft) {
            var item = work.requireReadable(actorId, projectId, entry.itemId());
            validateAssignment(actorId, projectId, item, entry.userId());
        }
        List<ConflictView> conflicts = conflicts(projectId, draft, settings);
        String conflictReason = trim(change.conflictReason(), 2000);
        if (!conflicts.isEmpty() && conflictReason.isBlank())
            throw new BusinessException(HttpStatus.CONFLICT, "PLAN_CONFLICT_REASON_REQUIRED",
                    "计划存在人员超载、目标日期或依赖冲突，请填写保留冲突的原因");
        int version = plan.publishedVersion() + 1;
        Instant now = Instant.now();
        List<Allocation> before = schedules.currentPublished(projectId);
        schedules.insertVersion(projectId, version, reason, conflictReason, actorId, now);
        schedules.insertPublished(projectId, version, draft);
        if (schedules.setPublished(projectId, change.revision(), plan.publishedVersion(), actorId, now) != 1) throw stale();
        Set<String> recipients = new LinkedHashSet<>();
        before.forEach(a -> recipients.add(a.userId()));
        draft.forEach(a -> recipients.add(a.userId()));
        recipients.remove(actorId);
        var active = projects.members(actorId, projectId).stream()
                .filter(ProjectService.ProjectMember::enabled).map(ProjectService.ProjectMember::id).collect(java.util.stream.Collectors.toSet());
        recipients.retainAll(active);
        for (String recipient : recipients)
            schedules.notifyPublished(UUID.randomUUID().toString(), projectId, version, recipient, now);
        return new PublishResult(version, conflicts, now);
    }

    private Plan ensurePlan(String projectId, String actorId) {
        Plan plan = schedules.plan(projectId);
        if (plan == null) {
            schedules.insertPlan(projectId, actorId, Instant.now());
            plan = schedules.plan(projectId);
        }
        return plan;
    }
    private void validateAssignment(String actorId, String projectId, WorkRepository.WorkRow item, String userId) {
        if (!Set.of("TASK", "BUG").contains(item.type()) || TERMINAL.contains(item.status()))
            throw invalid("SCHEDULE_ITEM_INVALID", "只允许为未结束的任务或 BUG 排期");
        if (workRepository.children(projectId, item.id()).stream().anyMatch(child -> !TERMINAL.contains(child.status())))
            throw invalid("SCHEDULE_PARENT_INVALID", "父任务由子任务汇总，请为具体子任务排期");
        if (!userId.equals(item.ownerId()) && !workRepository.collaborators(item.id()).contains(userId))
            throw invalid("SCHEDULE_MEMBER_INVALID", "排期成员须为工作项负责人或协作者");
        if (projects.activeScopeMembers(actorId, projectId, item.subsystemId()).stream()
                .noneMatch(member -> member.id().equals(userId)))
            throw invalid("SCHEDULE_MEMBER_INVALID", "排期成员须仍可访问工作项");
    }
    private List<ConflictView> conflicts(String projectId, List<Allocation> draft, Settings settings) {
        Map<String, BigDecimal> byPersonDay = new HashMap<>();
        Map<String, LocalDate> earliest = new HashMap<>();
        Map<String, LocalDate> latest = new HashMap<>();
        List<ConflictView> result = new ArrayList<>();
        for (Allocation entry : draft) {
            byPersonDay.merge(entry.userId() + ":" + entry.workDate(), entry.hours(), BigDecimal::add);
            earliest.merge(entry.itemId(), entry.workDate(), (a,b) -> a.isBefore(b) ? a : b);
            latest.merge(entry.itemId(), entry.workDate(), (a,b) -> a.isAfter(b) ? a : b);
            var item = workRepository.find(projectId, entry.itemId());
            if (item.targetDate() != null && entry.workDate().isAfter(item.targetDate()))
                result.add(new ConflictView("AFTER_TARGET_DATE", entry.userId(), entry.itemId(), entry.workDate(),
                        entry.hours(), null));
        }
        for (var allocation : byPersonDay.entrySet()) {
            int separator = allocation.getKey().lastIndexOf(':');
            String userId = allocation.getKey().substring(0, separator);
            LocalDate date = LocalDate.parse(allocation.getKey().substring(separator+1));
            BigDecimal base = defaultHours(settings, date);
            CapacityDay override = schedules.capacityDay(userId, date);
            if (override != null && override.baseHours() != null) base = override.baseHours();
            BigDecimal available = base.subtract(override == null ? BigDecimal.ZERO : override.leaveHours())
                    .subtract(override == null ? BigDecimal.ZERO : override.reservedHours()).max(BigDecimal.ZERO);
            BigDecimal total = allocation.getValue().add(schedules.crossProjectHours(userId, date, projectId));
            if (total.compareTo(available) > 0)
                result.add(new ConflictView("OVER_CAPACITY", userId, null, date, total, available));
        }
        for (var dependency : schedules.dependencies(projectId)) {
            LocalDate predecessorEnd = latest.get(dependency.predecessorId());
            LocalDate successorStart = earliest.get(dependency.successorId());
            if (predecessorEnd != null && successorStart != null && predecessorEnd.isAfter(successorStart))
                result.add(new ConflictView("DEPENDENCY_DATE", null, dependency.successorId(), successorStart,
                        null, null));
        }
        return result;
    }
    private ProjectService.ProjectDetail requireManager(String actorId, String projectId, boolean writable) {
        var project = projects.requireResourceScope(actorId, projectId, null, writable);
        if (!project.roles().contains("MANAGER"))
            throw new BusinessException(HttpStatus.FORBIDDEN, "PLAN_MANAGER_REQUIRED", "只有项目经理可以编制排期和查看团队容量");
        return project;
    }
    private static LocalDate weekStart(LocalDate day) {
        if (day == null || day.getDayOfWeek() != DayOfWeek.MONDAY)
            throw invalid("WEEK_INVALID", "请选择周一作为一周的开始日期");
        return day;
    }
    private static BigDecimal defaultHours(Settings settings, LocalDate date) {
        return date.getDayOfWeek() == DayOfWeek.SATURDAY || date.getDayOfWeek() == DayOfWeek.SUNDAY
                ? settings.weekendHours() : settings.weekdayHours();
    }
    private static void hours(BigDecimal value, boolean positive) {
        if (value == null || value.scale() > 2 || value.signum() < 0 || value.compareTo(new BigDecimal("24")) > 0
                || (positive && value.signum() == 0)) throw invalid("HOURS_INVALID", "工时须为 0 至 24，最多两位小数");
    }
    private static String trim(String value, int max) {
        String text = value == null ? "" : value.strip();
        if (text.length() > max) throw invalid("TEXT_TOO_LONG", "说明超过长度限制");
        return text;
    }
    private static BusinessException invalid(String code, String message) {
        return new BusinessException(HttpStatus.BAD_REQUEST, code, message);
    }
    private static BusinessException stale() {
        return new BusinessException(HttpStatus.CONFLICT, "STALE_SCHEDULE", "排期已变化，请刷新后重试");
    }
}
