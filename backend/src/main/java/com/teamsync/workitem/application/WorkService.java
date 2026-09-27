package com.teamsync.workitem.application;

import com.teamsync.document.application.DocumentService;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.project.application.ProjectService;
import com.teamsync.project.persistence.ProjectMapper;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.api.PageResult;
import com.teamsync.workitem.persistence.WorkRepository;
import com.teamsync.workitem.persistence.WorkRepository.WorkRow;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.math.BigDecimal;
import java.time.Instant;
import java.time.LocalDate;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;

@Service
public class WorkService {
    private static final Set<String> TYPES = Set.of("REQUIREMENT", "TASK", "BUG");
    private static final Set<String> SEVERITIES = Set.of("BLOCKER", "CRITICAL", "MAJOR", "MINOR");
    private static final Set<String> TERMINAL = Set.of("DONE", "CLOSED", "CANCELLED", "WONT_FIX");
    private final WorkRepository work;
    private final ProjectService projects;
    private final ProjectMapper projectMapper;
    private final IdentityService identities;
    private final DocumentService documents;
    public WorkService(WorkRepository work, ProjectService projects, ProjectMapper projectMapper,
            IdentityService identities, DocumentService documents) {
        this.work = work; this.projects = projects; this.projectMapper = projectMapper;
        this.identities = identities; this.documents = documents;
    }
    public record WorkInput(String type, String subsystemId, String title, String description,
            String acceptanceCriteria, Integer priority, String severity, String ownerId, String reviewerId,
            String parentId, LocalDate targetDate, String targetVersion,
            BigDecimal estimatedHours, List<String> collaboratorIds,
            String detectedVersion, String environment, String stepsToReproduce, String expectedResult,
            String actualResult, String frequency, Long revision) {}
    public record TransitionInput(String toStatus, Long revision, String note, String fixSummary,
            String fixVersion, String verificationNote, String dispositionType, String dispositionReason, String duplicateOf) {}
    public record BlockInput(Boolean blocked, String reason, Long revision) {}
    public record WorkSummary(String id, String projectId, String subsystemId, String itemKey, String type,
            String title, String status, int priority, String severity, String ownerId, String reviewerId,
            String parentId, boolean blocked, LocalDate targetDate, String targetVersion,
            long revision, Instant updatedAt) {
        static WorkSummary from(WorkRow row) {
            return new WorkSummary(row.id(), row.projectId(), row.subsystemId(), row.itemKey(), row.type(),
                    row.title(), row.status(), row.priority(), row.severity(), row.ownerId(), row.reviewerId(),
                    row.parentId(), row.blocked(), row.targetDate(), row.targetVersion(),
                    row.revision(), row.updatedAt());
        }
    }
    public record WorkView(String id, String projectId, String subsystemId, String itemKey, String type,
            String title, String description, String acceptanceCriteria, String status, int priority,
            String severity, String ownerId, String reviewerId, String reporterId, String parentId,
            String duplicateOf, LocalDate targetDate, String targetVersion,
            BigDecimal estimatedHours, boolean blocked,
            String blockReason, String detectedVersion, String environment, String stepsToReproduce,
            String expectedResult, String actualResult, String frequency, String fixSummary, String fixVersion,
            String verificationNote, String dispositionType, String dispositionReason, long revision, Instant createdAt, Instant updatedAt,
            Instant statusChangedAt) {
        static WorkView from(WorkRow row) {
            return new WorkView(row.id(), row.projectId(), row.subsystemId(), row.itemKey(), row.type(),
                    row.title(), row.description(), row.acceptanceCriteria(), row.status(), row.priority(),
                    row.severity(), row.ownerId(), row.reviewerId(), row.reporterId(), row.parentId(),
                    row.duplicateOf(), row.targetDate(), row.targetVersion(), row.estimatedHours(),
                    row.blocked(), row.blockReason(),
                    row.detectedVersion(), row.environment(), row.stepsToReproduce(), row.expectedResult(),
                    row.actualResult(), row.frequency(), row.fixSummary(), row.fixVersion(), row.verificationNote(),
                    row.dispositionType(), row.dispositionReason(), row.revision(), row.createdAt(), row.updatedAt(), row.statusChangedAt());
        }
    }
    public record EventView(String id, String actorId, String actorName, String action, String fromStatus,
            String toStatus, String note, Instant createdAt) {
        static EventView from(WorkRepository.EventRow row) {
            return new EventView(row.id(), row.actorId(), row.actorName(), row.action(), row.fromStatus(),
                    row.toStatus(), row.note(), row.createdAt());
        }
    }
    public record DocumentLinkView(String documentId, String versionId, String versionLabel, String title,
            int versionNumber, boolean newerAvailable) {
        static DocumentLinkView from(WorkRepository.DocumentLink row) {
            return new DocumentLinkView(row.documentId(), row.versionId(), row.versionLabel(), row.title(),
                    row.versionNumber(), row.latestVersionNumber() > row.versionNumber());
        }
    }
    public record AttachmentView(String id, String fileName, String mimeType, long byteSize,
            String sha256, Instant createdAt) {
        public static AttachmentView from(WorkRepository.AttachmentRow row) {
            return new AttachmentView(row.id(), row.fileName(), row.mimeType(), row.byteSize(),
                    row.sha256(), row.createdAt());
        }
    }
    public record WorkDetail(WorkView item, WorkSummary parent, List<WorkSummary> children,
            List<String> collaboratorIds, List<EventView> history,
            List<DocumentLinkView> documents, List<String> predecessorIds, List<String> dependentIds,
            List<AttachmentView> attachments, List<String> allowedTransitions,
            boolean canEdit, boolean canCoordinate) {}

    @Transactional(readOnly = true)
    public PageResult<WorkSummary> list(String actorId, String projectId, String type, String status,
            String ownerId, int page, int size) {
        projects.detail(actorId, projectId);
        if (type != null && !TYPES.contains(type)) throw invalid("TYPE_INVALID", "工作项类型不正确");
        return new PageResult<>(work.listVisible(projectId, actorId, type, status, ownerId,
                size, (page - 1) * size).stream().map(WorkSummary::from).toList(),
                work.countVisible(projectId, actorId, type, status, ownerId), page, size);
    }
    @Transactional(readOnly = true)
    public PageResult<WorkSummary> mine(String actorId, int page, int size) {
        identities.view(actorId);
        return new PageResult<>(work.mine(actorId, size, (page - 1) * size).stream()
                .map(WorkSummary::from).toList(), work.countMine(actorId), page, size);
    }
    @Transactional(readOnly = true)
    public List<IdentityService.AccountOption> eligibleMembers(String actorId, String projectId, String subsystemId) {
        return projects.activeScopeMembers(actorId, projectId, subsystemId).stream()
                .map(m -> new IdentityService.AccountOption(m.id(), m.username(), m.displayName())).toList();
    }
    @Transactional(readOnly = true)
    public WorkDetail detail(String actorId, String projectId, String itemId) {
        WorkRow row = requireReadable(actorId, projectId, itemId);
        var project = projects.detail(actorId, projectId);
        boolean writable = !project.project().status().equals("ARCHIVED") && !TERMINAL.contains(row.status());
        WorkRow parent = row.parentId() == null ? null : work.find(projectId, row.parentId());
        return new WorkDetail(WorkView.from(row), parent == null ? null : WorkSummary.from(parent),
                work.children(projectId, itemId).stream().map(WorkSummary::from).toList(),
                work.collaborators(itemId),
                work.events(itemId).stream().map(EventView::from).toList(),
                work.documentLinks(itemId).stream().map(DocumentLinkView::from).toList(),
                work.predecessors(itemId), work.dependents(itemId),
                work.attachments(itemId).stream().map(AttachmentView::from).toList(),
                allowedTransitions(actorId, row), writable && canEdit(actorId, row, project.roles()),
                writable && canCoordinate(actorId, row, project.roles()));
    }
    @Transactional
    public WorkDetail create(String actorId, String projectId, WorkInput input) {
        identities.serializePermissionChange();
        var project = projects.requireResourceScope(actorId, projectId, input.subsystemId(), true);
        if (input.type() == null || !TYPES.contains(input.type())) throw invalid("TYPE_INVALID", "工作项类型不正确");
        if (input.type().equals("REQUIREMENT") && !has(project.roles(), "PRODUCT", "MANAGER"))
            throw forbidden("只有产品或项目经理可以创建需求");
        Normalized normalized = normalize(actorId, projectId, input, project.roles(), null);
        projectMapper.lockProject(projectId);
        int serial = work.nextSerial(projectId);
        Instant now = Instant.now();
        String id = UUID.randomUUID().toString();
        String status = switch (input.type()) {
            case "REQUIREMENT" -> "DRAFT";
            case "TASK" -> "TODO";
            default -> "NEW";
        };
        WorkRow row = new WorkRow(id, projectId, input.subsystemId(), serial,
                project.project().projectKey() + "-" + serial, input.type(), normalized.title(),
                normalized.description(), normalized.acceptanceCriteria(), status, normalized.priority(),
                normalized.severity(), normalized.ownerId(), normalized.reviewerId(), actorId,
                normalized.parentId(), null, normalized.targetDate(), normalized.targetVersion(),
                normalized.estimatedHours(), false, "",
                normalized.detectedVersion(), normalized.environment(), normalized.steps(), normalized.expected(),
                normalized.actual(), normalized.frequency(), null, null, null, null, null, 0, now, now, now);
        work.insert(row);
        work.replaceCollaborators(id, normalized.collaborators());
        String eventId = event(id, actorId, "CREATED", null, status, "");
        if (row.ownerId() != null && !row.ownerId().equals(actorId))
            notifyRecipient(row, row.ownerId(), actorId, "ASSIGNED", eventId);
        return detail(actorId, projectId, id);
    }
    @Transactional
    public WorkDetail update(String actorId, String projectId, String itemId, WorkInput input) {
        identities.serializePermissionChange();
        WorkRow row = requireWritable(actorId, projectId, itemId);
        requireRevision(row, input.revision());
        var project = projects.requireResourceScope(actorId, projectId, row.subsystemId(), true);
        if (!row.type().equals(input.type()) || !java.util.Objects.equals(row.subsystemId(), input.subsystemId()))
            throw invalid("SCOPE_IMMUTABLE", "资料类型与子系统归属不可原地改变");
        if (TERMINAL.contains(row.status())) throw conflict("已结束的工作项不能编辑，请按流程重新打开");
        if (!canEdit(actorId, row, project.roles())) throw forbidden("无权编辑此工作项");
        Normalized normalized = normalize(actorId, projectId, input, project.roles(), row);
        if (row.type().equals("REQUIREMENT") && !Set.of("DRAFT", "IN_REVIEW").contains(row.status())
                && !row.acceptanceCriteria().equals(normalized.acceptanceCriteria()))
            throw conflict("已确认需求的验收标准不可直接改写，请先退回草稿");
        if (!java.util.Objects.equals(row.ownerId(), normalized.ownerId())
                && !canAssign(actorId, project.roles(), row.type())) throw forbidden("只有授权角色可以调整负责人");
        if (!java.util.Objects.equals(row.reviewerId(), normalized.reviewerId())
                && !canAssign(actorId, project.roles(), row.type())) throw forbidden("只有授权角色可以调整验收人");
        WorkRow updated = new WorkRow(row.id(), row.projectId(), row.subsystemId(), row.serialNo(), row.itemKey(),
                row.type(), normalized.title(), normalized.description(), normalized.acceptanceCriteria(),
                row.status(), normalized.priority(), normalized.severity(), normalized.ownerId(),
                normalized.reviewerId(), row.reporterId(), normalized.parentId(), row.duplicateOf(),
                normalized.targetDate(), normalized.targetVersion(), normalized.estimatedHours(),
                row.blocked(), row.blockReason(),
                normalized.detectedVersion(), normalized.environment(), normalized.steps(), normalized.expected(),
                normalized.actual(), normalized.frequency(), row.fixSummary(), row.fixVersion(),
                row.verificationNote(), row.dispositionType(), row.dispositionReason(), row.revision()+1, row.createdAt(), Instant.now(),
                row.statusChangedAt());
        if (work.update(updated, row.revision()) != 1) throw stale();
        work.replaceCollaborators(itemId, normalized.collaborators());
        String eventId = event(itemId, actorId, "UPDATED", row.status(), row.status(), "");
        if (normalized.ownerId() != null && !normalized.ownerId().equals(row.ownerId()))
            notifyRecipient(row, normalized.ownerId(), actorId, "ASSIGNED", eventId);
        return detail(actorId, projectId, itemId);
    }
    @Transactional
    public WorkDetail transition(String actorId, String projectId, String itemId, TransitionInput change) {
        identities.serializePermissionChange();
        WorkRow row = requireWritable(actorId, projectId, itemId);
        requireRevision(row, change.revision());
        if (change.toStatus() == null || !allowedTransitions(actorId, row).contains(change.toStatus()))
            throw forbidden("当前角色或状态不允许此流转");
        String to = change.toStatus();
        String note = trim(change.note(), 2000);
        if (Set.of("DRAFT", "IN_PROGRESS", "REOPENED", "CANCELLED").contains(to)
                && !Set.of("DRAFT", "TODO", "CONFIRMED", "TRIAGE").contains(row.status())
                && note.isBlank()) throw invalid("REASON_REQUIRED", "退回、重开或取消须填写原因");
        if (to.equals("CANCELLED") && note.isBlank()) throw invalid("REASON_REQUIRED", "取消须填写原因");
        String fixSummary = row.fixSummary();
        String fixVersion = row.fixVersion();
        String verificationNote = row.verificationNote();
        String dispositionType = row.dispositionType();
        String dispositionReason = row.dispositionReason();
        String duplicateOf = row.duplicateOf();
        if (row.type().equals("BUG") && to.equals("VERIFYING")) {
            fixSummary = required(change.fixSummary(), 10000, "请填写修复说明");
            fixVersion = required(change.fixVersion(), 64, "请填写可验证的修复版本");
        }
        if (row.type().equals("BUG") && Set.of("CLOSED", "REOPENED").contains(to)
                && row.status().equals("VERIFYING"))
            verificationNote = required(change.verificationNote(), 10000, "请填写测试回归记录");
        if (row.type().equals("BUG") && to.equals("WONT_FIX")) {
            dispositionType = change.dispositionType();
            if (dispositionType == null || !Set.of("DUPLICATE", "NOT_BUG", "CANNOT_REPRODUCE", "OTHER").contains(dispositionType))
                throw invalid("DISPOSITION_REQUIRED", "请选择不处理类别");
            dispositionReason = required(change.dispositionReason(), 2000, "不处理缺陷须填写原因");
            duplicateOf = change.duplicateOf();
            if (dispositionType.equals("DUPLICATE")) {
                if (duplicateOf == null || duplicateOf.isBlank())
                    throw invalid("DUPLICATE_REQUIRED", "重复缺陷必须关联原 BUG");
                WorkRow duplicate = requireReadable(actorId, projectId, duplicateOf);
                if (!duplicate.type().equals("BUG") || duplicate.id().equals(itemId))
                    throw invalid("DUPLICATE_INVALID", "重复缺陷必须关联同项目可访问的另一条 BUG");
            } else if (duplicateOf != null) {
                throw invalid("DUPLICATE_INVALID", "仅重复缺陷可关联原 BUG");
            }
        }
        if (row.type().equals("BUG") && to.equals("FIXING") && row.ownerId() == null)
            throw invalid("OWNER_REQUIRED", "修复前须指派研发负责人");
        Instant now = Instant.now();
        if (work.transition(itemId, row.revision(), to, fixSummary, fixVersion,
                verificationNote, dispositionType, dispositionReason, duplicateOf, now) != 1) throw stale();
        String eventId = event(itemId, actorId, "STATUS_CHANGED", row.status(), to, note);
        if (row.type().equals("BUG") && to.equals("VERIFYING"))
            notifyRecipient(row, row.reviewerId(), actorId, "VERIFY", eventId);
        if (row.type().equals("BUG") && to.equals("REOPENED"))
            notifyRecipient(row, row.ownerId(), actorId, "STATUS", eventId);
        return detail(actorId, projectId, itemId);
    }
    @Transactional
    public WorkDetail setBlocked(String actorId, String projectId, String itemId, BlockInput change) {
        identities.serializePermissionChange();
        WorkRow row = requireWritable(actorId, projectId, itemId);
        requireRevision(row, change.revision());
        var roles = projects.detail(actorId, projectId).roles();
        if (!actorId.equals(row.ownerId()) && !roles.contains("MANAGER")) throw forbidden("只有负责人或项目经理可以标记阻塞");
        if (TERMINAL.contains(row.status())) throw conflict("已结束的工作项不能标记阻塞");
        if (change.blocked() == null) throw invalid("BLOCK_INVALID", "阻塞标记不正确");
        String reason = change.blocked() ? required(change.reason(), 2000, "阻塞时须填写原因") : "";
        if (work.setBlocked(itemId, row.revision(), change.blocked(), reason, Instant.now()) != 1) throw stale();
        event(itemId, actorId, change.blocked() ? "BLOCKED" : "UNBLOCKED", row.status(), row.status(), reason);
        return detail(actorId, projectId, itemId);
    }
    @Transactional
    public WorkDetail linkDocument(String actorId, String projectId, String itemId, String documentId, String versionId) {
        identities.serializePermissionChange();
        WorkRow row = requireWritable(actorId, projectId, itemId);
        var project = projects.detail(actorId, projectId);
        if (!canCoordinate(actorId, row, project.roles())) throw forbidden("无权为此工作项关联资料");
        var document = documents.requireReadableRow(actorId, projectId, documentId);
        if (document.subsystemId() != null && !document.subsystemId().equals(row.subsystemId()))
            throw invalid("SCOPE_MISMATCH", "不能将受限子系统资料关联到更宽或其他范围");
        documents.version(actorId, projectId, documentId, versionId);
        work.linkDocument(projectId, itemId, documentId, versionId, actorId, Instant.now());
        event(itemId, actorId, "DOCUMENT_LINKED", row.status(), row.status(), "关联固定资料版本");
        return detail(actorId, projectId, itemId);
    }
    @Transactional
    public WorkDetail addDependency(String actorId, String projectId, String itemId, String predecessorId) {
        identities.serializePermissionChange();
        WorkRow row = requireWritable(actorId, projectId, itemId);
        var project = projects.detail(actorId, projectId);
        if (!canCoordinate(actorId, row, project.roles())) throw forbidden("无权设置任务依赖");
        WorkRow before = requireReadable(actorId, projectId, predecessorId);
        if (before.id().equals(itemId) || !java.util.Objects.equals(before.subsystemId(), row.subsystemId()))
            throw invalid("DEPENDENCY_INVALID", "依赖必须属于同一项目和子系统，且不能指向自身");
        ArrayDeque<String> pending = new ArrayDeque<>();
        Set<String> visited = new java.util.HashSet<>();
        pending.add(itemId);
        while (!pending.isEmpty()) {
            String current = pending.removeFirst();
            if (current.equals(predecessorId)) throw conflict("任务依赖不能形成循环");
            if (visited.add(current)) pending.addAll(work.successors(current));
            if (visited.size() > 10000) throw conflict("依赖关系过多，无法安全验证");
        }
        work.addDependency(projectId, predecessorId, itemId, actorId, Instant.now());
        event(itemId, actorId, "DEPENDENCY_ADDED", row.status(), row.status(), "新增前置任务");
        return detail(actorId, projectId, itemId);
    }
    @Transactional(readOnly = true)
    public WorkRow requireReadable(String actorId, String projectId, String itemId) {
        WorkRow row = work.find(projectId, itemId);
        if (row == null) throw BusinessException.notFound();
        projects.requireResourceScope(actorId, projectId, row.subsystemId(), false);
        return row;
    }
    public WorkRow requireWritable(String actorId, String projectId, String itemId) {
        WorkRow row = work.lock(projectId, itemId);
        if (row == null) throw BusinessException.notFound();
        projects.requireResourceScope(actorId, projectId, row.subsystemId(), true);
        return row;
    }
    public boolean canCoordinate(String actorId, WorkRow row, List<String> roles) {
        return roles.contains("MANAGER") || actorId.equals(row.ownerId())
                || (row.type().equals("REQUIREMENT") && roles.contains("PRODUCT"));
    }
    private static boolean canEdit(String actorId, WorkRow row, List<String> roles) {
        return roles.contains("MANAGER") || actorId.equals(row.ownerId())
                || (row.type().equals("TASK") && actorId.equals(row.reporterId()))
                || (row.type().equals("REQUIREMENT") && roles.contains("PRODUCT"))
                || (row.type().equals("BUG") && actorId.equals(row.reporterId())
                    && Set.of("NEW", "TRIAGE", "REOPENED").contains(row.status()));
    }
    private static boolean canAssign(String actorId, List<String> roles, String type) {
        return roles.contains("MANAGER")
                || (type.equals("REQUIREMENT") && roles.contains("PRODUCT"))
                || (type.equals("TASK") && !roles.isEmpty())
                || (type.equals("BUG") && (roles.contains("TEST") || roles.contains("DEVELOPMENT")));
    }
    private List<String> allowedTransitions(String actorId, WorkRow row) {
        return allowedTransitionsFor(actorId, row, projects.detail(actorId, row.projectId()).roles());
    }
    public List<String> allowedTransitionsFor(String actorId, WorkRow row, List<String> roles) {
        boolean manager = roles.contains("MANAGER");
        boolean owner = actorId.equals(row.ownerId());
        boolean product = roles.contains("PRODUCT");
        boolean tester = roles.contains("TEST") || actorId.equals(row.reviewerId());
        List<String> allowed = new ArrayList<>();
        switch (row.type()) {
            case "REQUIREMENT" -> {
                switch (row.status()) {
                    case "DRAFT" -> { if (owner || product || manager) allowed.add("IN_REVIEW"); }
                    case "IN_REVIEW" -> { if (product || manager) { allowed.add("CONFIRMED"); allowed.add("DRAFT"); } }
                    case "CONFIRMED" -> { if (owner || manager) allowed.add("IN_PROGRESS"); }
                    case "IN_PROGRESS" -> { if (owner || manager) allowed.add("IN_ACCEPTANCE"); }
                    case "IN_ACCEPTANCE" -> { if (product || manager) { allowed.add("DONE"); allowed.add("IN_PROGRESS"); } }
                }
            }
            case "TASK" -> {
                switch (row.status()) {
                    case "TODO" -> { if (owner || manager) allowed.add("IN_PROGRESS"); }
                    case "IN_PROGRESS" -> { if (owner || manager) allowed.add("IN_ACCEPTANCE"); }
                    case "IN_ACCEPTANCE" -> {
                        if (manager || (row.reviewerId() != null && actorId.equals(row.reviewerId()))) {
                            allowed.add("DONE"); allowed.add("IN_PROGRESS");
                        }
                    }
                }
            }
            case "BUG" -> {
                switch (row.status()) {
                    case "NEW" -> { if (tester || manager) { allowed.add("TRIAGE"); allowed.add("WONT_FIX"); } }
                    case "TRIAGE" -> {
                        if (owner || manager) allowed.add("FIXING");
                        if (tester || manager) allowed.add("WONT_FIX");
                    }
                    case "FIXING" -> { if (owner || manager) allowed.add("VERIFYING"); }
                    case "VERIFYING" -> { if (tester || manager) { allowed.add("CLOSED"); allowed.add("REOPENED"); } }
                    case "REOPENED" -> { if (owner || manager) allowed.add("FIXING"); }
                    case "WONT_FIX", "CLOSED" -> { if (tester || manager) allowed.add("REOPENED"); }
                }
            }
        }
        if (manager && !TERMINAL.contains(row.status())) allowed.add("CANCELLED");
        return allowed;
    }
    private Normalized normalize(String actorId, String projectId, WorkInput input, List<String> roles, WorkRow current) {
        String type = input.type();
        String title = required(input.title(), 200, "请填写工作项标题");
        String description = trim(input.description(), 20000);
        if (description.isBlank() && !type.equals("BUG")) throw invalid("DESCRIPTION_REQUIRED", "请填写工作项说明");
        String criteria = trim(input.acceptanceCriteria(), 10000);
        if (type.equals("REQUIREMENT") && criteria.isBlank()) throw invalid("CRITERIA_REQUIRED", "需求必须填写验收标准");
        if (input.priority() == null || input.priority() < 0 || input.priority() > 3)
            throw invalid("PRIORITY_INVALID", "优先级应为 P0 至 P3");
        if (input.estimatedHours() != null && (input.estimatedHours().signum() < 0
                || input.estimatedHours().compareTo(new BigDecimal("999999.99")) > 0
                || input.estimatedHours().scale() > 2)) throw invalid("ESTIMATE_INVALID", "估算工时格式不正确");
        String severity = type.equals("BUG") ? input.severity() : null;
        if (type.equals("BUG") && (severity == null || !SEVERITIES.contains(severity)))
            throw invalid("SEVERITY_REQUIRED", "BUG 必须选择严重程度");
        String detected = trimNullable(input.detectedVersion(), 64);
        String environment = trimNullable(input.environment(), 200);
        String steps = trimNullable(input.stepsToReproduce(), 10000);
        String expected = trimNullable(input.expectedResult(), 10000);
        String actual = trimNullable(input.actualResult(), 10000);
        String frequency = trimNullable(input.frequency(), 24);
        if (type.equals("BUG") && (environment == null || steps == null || expected == null || actual == null))
            throw invalid("BUG_EVIDENCE_REQUIRED", "BUG 须填写环境、复现步骤、预期和实际结果；未知可明确写“未知”");
        List<ProjectService.ProjectMember> scope = projects.activeScopeMembers(actorId, projectId, input.subsystemId());
        Set<String> eligible = scope.stream().map(ProjectService.ProjectMember::id).collect(Collectors.toSet());
        String owner = input.ownerId();
        if (owner == null && current == null && !type.equals("BUG")) owner = actorId;
        if (owner != null && !eligible.contains(owner)) throw invalid("OWNER_INVALID", "负责人必须可访问此工作项");
        String reviewer = input.reviewerId();
        if (reviewer == null && current == null && type.equals("BUG") && roles.contains("TEST")) reviewer = actorId;
        if (reviewer != null && !eligible.contains(reviewer)) throw invalid("REVIEWER_INVALID", "验收人必须可访问此工作项");
        if (type.equals("BUG") && owner != null && !hasMemberRole(scope, owner, "DEVELOPMENT", "MANAGER"))
            throw invalid("OWNER_ROLE_INVALID", "BUG 修复负责人须具备研发或经理角色");
        if (type.equals("BUG") && reviewer != null && !hasMemberRole(scope, reviewer, "TEST", "MANAGER"))
            throw invalid("REVIEWER_ROLE_INVALID", "BUG 验证人须具备测试或经理角色");
        if (type.equals("REQUIREMENT") && owner != null && !hasMemberRole(scope, owner, "PRODUCT", "MANAGER"))
            throw invalid("OWNER_ROLE_INVALID", "需求负责人须具备产品或经理角色");
        if (current == null && owner != null && !owner.equals(actorId) && !canAssign(actorId, roles, type))
            throw forbidden("当前角色不能给他人分派工作项");
        if (current == null && reviewer != null && !reviewer.equals(actorId) && !canAssign(actorId, roles, type))
            throw forbidden("当前角色不能指定他人验收");
        List<String> collaborators = new ArrayList<>(new LinkedHashSet<>(input.collaboratorIds() == null
                ? List.of() : input.collaboratorIds()));
        if (collaborators.size() > 100 || !eligible.containsAll(collaborators))
            throw invalid("COLLABORATORS_INVALID", "协作者必须可访问此工作项");
        String parentId = input.parentId();
        if (parentId != null) {
            WorkRow parent = work.find(projectId, parentId);
            if (parent == null || !Set.of("REQUIREMENT", "TASK").contains(parent.type())
                    || !java.util.Objects.equals(parent.subsystemId(), input.subsystemId()))
                throw invalid("PARENT_INVALID", "父工作项须属于同项目、同子系统的需求或任务");
            if (current != null && current.id().equals(parentId)) throw invalid("PARENT_INVALID", "不能将自己设为父工作项");
        }
        if (current != null && !java.util.Objects.equals(current.parentId(), parentId))
            throw invalid("PARENT_IMMUTABLE", "父工作项创建后不能原地改变");
        return new Normalized(title, description, criteria, input.priority(), severity, owner, reviewer, parentId,
                input.targetDate(), trimNullable(input.targetVersion(), 64), input.estimatedHours(),
                collaborators, detected, environment, steps, expected,
                actual, frequency);
    }
    private static boolean hasMemberRole(List<ProjectService.ProjectMember> members, String userId, String... roles) {
        return members.stream().filter(m -> m.id().equals(userId)).anyMatch(m -> has(m.roles(), roles));
    }
    private static boolean has(List<String> roles, String... accepted) {
        for (String role : accepted) if (roles.contains(role)) return true;
        return false;
    }
    private static String required(String value, int max, String message) {
        String result = trim(value, max);
        if (result.isBlank()) throw invalid("FIELD_REQUIRED", message);
        return result;
    }
    private static String trim(String value, int max) {
        if (value == null) return "";
        String result = value.strip();
        if (result.length() > max) throw invalid("FIELD_TOO_LONG", "填写内容超过长度限制");
        return result;
    }
    private static String trimNullable(String value, int max) {
        String result = trim(value, max);
        return result.isEmpty() ? null : result;
    }
    private static void requireRevision(WorkRow row, Long revision) {
        if (revision == null || row.revision() != revision) throw stale();
    }
    private String event(String itemId, String actorId, String action, String from, String to, String note) {
        String id = UUID.randomUUID().toString();
        work.event(new WorkRepository.EventRow(id, itemId, actorId, "", action, from, to, note, Instant.now()));
        return id;
    }
    private void notifyRecipient(WorkRow row, String recipientId, String actorId, String type, String sourceId) {
        if (recipientId == null || recipientId.equals(actorId)) return;
        if (projects.activeScopeMembers(actorId, row.projectId(), row.subsystemId()).stream()
                .noneMatch(m -> m.id().equals(recipientId))) return;
        work.notify(UUID.randomUUID().toString(), recipientId, row.projectId(), row.id(), type, sourceId, Instant.now());
    }
    private static BusinessException invalid(String code, String message) {
        return new BusinessException(HttpStatus.BAD_REQUEST, code, message);
    }
    private static BusinessException forbidden(String message) {
        return new BusinessException(HttpStatus.FORBIDDEN, "WORK_WRITE_DENIED", message);
    }
    private static BusinessException conflict(String message) {
        return new BusinessException(HttpStatus.CONFLICT, "WORK_CONFLICT", message);
    }
    private static BusinessException stale() {
        return new BusinessException(HttpStatus.CONFLICT, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试");
    }
    private record Normalized(String title, String description, String acceptanceCriteria, int priority,
            String severity, String ownerId, String reviewerId, String parentId, LocalDate targetDate,
            String targetVersion, BigDecimal estimatedHours, List<String> collaborators,
            String detectedVersion, String environment,
            String steps, String expected, String actual, String frequency) {}
}
