package com.teamsync.workitem.application;

import com.teamsync.shared.api.BusinessException;
import com.teamsync.workitem.application.WorkService.WorkDetail;
import com.teamsync.workitem.application.WorkService.WorkInput;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.multipart.MultipartFile;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.UnaryOperator;

/** Saves a work item and its first attachments in one database transaction. */
@Service
public class WorkComposeService {
    private static final long MAX_BATCH_BYTES = 20L * 1024 * 1024;
    private final WorkService work;
    private final WorkAttachmentService attachments;

    public WorkComposeService(WorkService work, WorkAttachmentService attachments) {
        this.work = work;
        this.attachments = attachments;
    }

    public record FileSpec(String id, boolean inline) {}
    public record Payload(WorkInput item, List<FileSpec> files) {}

    @Transactional
    public WorkDetail create(String actorId, String projectId, Payload payload, List<MultipartFile> files) {
        validate(payload, files);
        WorkInput requested = payload.item();
        String temporaryOwner = "BUG".equals(requested.type()) ? null : actorId;
        WorkInput provisional = copy(requested, temporaryOwner, null, List.of(), null, UnaryOperator.identity());
        WorkDetail created = work.create(actorId, projectId, provisional);
        String owner = requested.ownerId() == null ? created.item().ownerId() : requested.ownerId();
        String reviewer = requested.reviewerId() == null ? created.item().reviewerId() : requested.reviewerId();
        return attachAndSave(actorId, projectId, created.item().id(), created.item().revision(),
                requested, owner, reviewer, payload.files(), files);
    }

    @Transactional
    public WorkDetail update(String actorId, String projectId, String itemId, Payload payload, List<MultipartFile> files) {
        validate(payload, files);
        WorkDetail existing = work.detail(actorId, projectId, itemId);
        if (!existing.canEdit()) throw new BusinessException(HttpStatus.FORBIDDEN, "WORK_EDIT_DENIED", "无权编辑此工作项");
        if (payload.item().revision() == null || payload.item().revision() != existing.item().revision())
            throw new BusinessException(HttpStatus.CONFLICT, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试");
        return attachAndSave(actorId, projectId, itemId, existing.item().revision(), payload.item(),
                payload.item().ownerId(), payload.item().reviewerId(), payload.files(), files);
    }

    private WorkDetail attachAndSave(String actorId, String projectId, String itemId, long revision,
            WorkInput requested, String owner, String reviewer, List<FileSpec> specs, List<MultipartFile> files) {
        Map<String, String> replacements = new HashMap<>();
        for (int index = 0; index < files.size(); index++) {
            FileSpec spec = specs.get(index);
            var saved = attachments.upload(actorId, projectId, itemId, revision++, files.get(index));
            if (spec.inline()) {
                if (!saved.mimeType().startsWith("image/")) throw invalid("内嵌图片必须是受支持的图片文件");
                replacements.put(marker(spec.id()), "/api/v1/projects/" + projectId + "/work-items/"
                        + itemId + "/attachments/" + saved.id() + "/preview");
            }
        }
        UnaryOperator<String> rewrite = value -> replace(value, replacements);
        WorkInput finalInput = copy(requested, owner, reviewer, requested.collaboratorIds(), revision, rewrite);
        return work.update(actorId, projectId, itemId, finalInput);
    }

    private static WorkInput copy(WorkInput source, String owner, String reviewer, List<String> collaborators,
            Long revision, UnaryOperator<String> rewrite) {
        return new WorkInput(source.type(), source.subsystemId(), source.title(), rewrite.apply(source.description()),
                rewrite.apply(source.acceptanceCriteria()), source.priority(), source.severity(), owner, reviewer,
                source.parentId(), source.targetDate(), source.targetVersion(), source.estimatedHours(), collaborators,
                source.detectedVersion(), source.environment(), rewrite.apply(source.stepsToReproduce()),
                rewrite.apply(source.expectedResult()), rewrite.apply(source.actualResult()), source.frequency(), revision);
    }

    private static void validate(Payload payload, List<MultipartFile> files) {
        if (payload == null || payload.item() == null || payload.files() == null || files == null
                || files.isEmpty() || files.size() > 8 || files.size() != payload.files().size())
            throw invalid("附件清单不正确；一次最多上传 8 个文件");
        Set<String> ids = new HashSet<>();
        long size = 0;
        String rich = String.join("\n", List.of(
                safe(payload.item().description()), safe(payload.item().acceptanceCriteria()),
                safe(payload.item().stepsToReproduce()), safe(payload.item().expectedResult()),
                safe(payload.item().actualResult())));
        for (int index = 0; index < files.size(); index++) {
            FileSpec spec = payload.files().get(index);
            MultipartFile file = files.get(index);
            if (spec == null || spec.id() == null || !spec.id().matches("[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}")
                    || !ids.add(spec.id()) || file == null || file.isEmpty())
                throw invalid("附件标识或文件不正确");
            size += file.getSize();
            if (spec.inline() && !rich.contains(marker(spec.id()))) throw invalid("内嵌图片未在正文中引用");
        }
        if (size > MAX_BATCH_BYTES) throw invalid("新建时附件总大小不能超过 20 MiB");
    }

    private static String marker(String id) { return "teamsync-pending:" + id; }
    private static String safe(String value) { return value == null ? "" : value; }
    private static String replace(String value, Map<String, String> replacements) {
        if (value == null) return null;
        String result = value;
        for (var entry : replacements.entrySet()) result = result.replace(entry.getKey(), entry.getValue());
        if (result.contains("teamsync-pending:")) throw invalid("正文包含未上传的图片引用");
        return result;
    }
    private static BusinessException invalid(String message) {
        return new BusinessException(HttpStatus.BAD_REQUEST, "ATTACHMENT_INVALID", message);
    }
}
