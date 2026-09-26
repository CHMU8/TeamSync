package com.teamsync.document.application;

import com.teamsync.collaboration.application.InboxService;
import com.teamsync.document.persistence.DocumentRepository;
import com.teamsync.document.persistence.DocumentRepository.DocumentRow;
import com.teamsync.document.persistence.DocumentRepository.VersionRow;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.project.application.ProjectService;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.api.PageResult;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.net.URI;
import java.time.Instant;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;

@Service
public class DocumentService {
    private static final Set<String> TYPES = Set.of("PROTOTYPE", "UI", "MARKDOWN", "API");
    private final DocumentRepository documents;
    private final ProjectService projects;
    private final IdentityService identities;
    private final OpenApiContract openApi;
    private final InboxService inbox;
    public DocumentService(DocumentRepository documents, ProjectService projects, IdentityService identities,
            OpenApiContract openApi, InboxService inbox) {
        this.documents = documents; this.projects = projects; this.identities = identities;
        this.openApi = openApi; this.inbox = inbox;
    }

    @Transactional(readOnly = true)
    public PageResult<DocumentSummary> list(String actorId, String projectId, int page, int size) {
        var project = projects.detail(actorId, projectId);
        boolean manager = project.roles().contains("MANAGER");
        List<DocumentSummary> items = documents.listVisible(projectId, actorId, size, (page - 1) * size).stream()
                .map(row -> summary(row, row.authorId().equals(actorId) || manager)).toList();
        return new PageResult<>(items, documents.countVisible(projectId, actorId), page, size);
    }
    @Transactional(readOnly = true)
    public DocumentDetail detail(String actorId, String projectId, String documentId) {
        DocumentRow row = requireReadableRow(actorId, projectId, documentId);
        boolean editor = canEdit(actorId, row);
        VersionView current = row.currentVersionId() == null ? null
                : versionView(documents.version(row.id(), row.currentVersionId()));
        DraftView draft = editor ? draftView(row) : null;
        return new DocumentDetail(summary(row, editor), current, draft, documents.follows(row.id(), actorId));
    }
    @Transactional
    public DocumentDetail create(String actorId, String projectId, String subsystemId, String type,
            String title, String summary, String body, String linkUrl, String linkKind, String openapiSource) {
        identities.serializePermissionChange();
        var project = projects.requireDocumentScope(actorId, projectId, subsystemId, true);
        if (type == null || !TYPES.contains(type)) throw invalid("DOCUMENT_TYPE_INVALID", "资料类型不正确");
        if (!canPublishType(type, project.roles())) throw forbidden("当前项目角色不能创建此类资料");
        DraftFields fields = fields(type, title, summary, body, linkUrl, linkKind, openapiSource);
        Instant now = Instant.now();
        String id = UUID.randomUUID().toString();
        DocumentRow row = new DocumentRow(id, projectId, subsystemId, type, fields.title(), fields.summary(),
                fields.body(), fields.linkUrl(), fields.linkKind(), fields.openApiJson(), actorId,
                0, 0, null, true, now, now);
        documents.insert(row);
        audit(projectId, actorId, "DOCUMENT_CREATED", id);
        return new DocumentDetail(summary(row, true), null, draftView(row), false);
    }
    @Transactional
    public DocumentDetail saveDraft(String actorId, String projectId, String documentId, long revision,
            String title, String summary, String body, String linkUrl, String linkKind, String openapiSource) {
        identities.serializePermissionChange();
        DocumentRow row = requireEditableRow(actorId, projectId, documentId, true);
        if (row.revision() != revision) throw stale();
        DraftFields fields = fields(row.type(), title, summary, body, linkUrl, linkKind, openapiSource);
        if (documents.updateDraft(row.id(), revision, fields.title(), fields.summary(), fields.body(),
                fields.linkUrl(), fields.linkKind(), fields.openApiJson(), Instant.now()) != 1) throw stale();
        audit(projectId, actorId, "DOCUMENT_DRAFT_SAVED", row.id());
        return detail(actorId, projectId, documentId);
    }
    @Transactional
    public VersionView publish(String actorId, String projectId, String documentId, long revision,
            String versionLabel, String changeSummary, List<String> notifyUserIds, List<String> confirmUserIds) {
        identities.serializePermissionChange();
        DocumentRow row = requireEditableRow(actorId, projectId, documentId, true);
        var project = projects.requireDocumentScope(actorId, projectId, row.subsystemId(), true);
        if (!canPublishType(row.type(), project.roles())) throw forbidden("当前项目角色不能发布此类资料");
        if (row.revision() != revision) throw stale();
        if (!row.draftDirty()) throw invalid("NO_DRAFT_CHANGE", "草稿没有待发布的变更");
        if (versionLabel == null || versionLabel.isBlank() || versionLabel.strip().length() > 64
                || changeSummary == null || changeSummary.isBlank() || changeSummary.strip().length() > 2000)
            throw invalid("PUBLICATION_INVALID", "请填写版本号和变更说明");
        if (documents.versions(row.id()).stream().anyMatch(v -> v.versionLabel().equals(versionLabel.strip())))
            throw new BusinessException(HttpStatus.CONFLICT, "VERSION_EXISTS", "此版本号已经发布");
        List<DocumentRepository.AttachmentRow> attachments = documents.attachments(row.id(), null);
        if (Set.of("PROTOTYPE", "UI").contains(row.type()) && row.draftLinkUrl() == null && attachments.isEmpty())
            throw invalid("CONTENT_REQUIRED", "原型或 UI 资料至少需要链接或附件");
        if (Set.of("MARKDOWN", "API").contains(row.type()) && row.draftBody().isBlank()
                && row.draftOpenapiJson() == null && attachments.isEmpty())
            throw invalid("CONTENT_REQUIRED", "请填写正文、导入 OpenAPI 契约或上传附件");
        List<ProjectService.ProjectMember> eligible = projects.activeScopeMembers(actorId, projectId, row.subsystemId());
        Set<String> validIds = eligible.stream().map(ProjectService.ProjectMember::id).collect(java.util.stream.Collectors.toSet());
        Set<String> explicit = checkedRecipients(notifyUserIds, validIds);
        Set<String> confirm = checkedRecipients(confirmUserIds, validIds);
        Set<String> recipients = new LinkedHashSet<>();
        for (var member : eligible) {
            if (member.roles().contains("DEVELOPMENT") || member.roles().contains("TEST")) recipients.add(member.id());
        }
        for (String follower : documents.followers(row.id())) if (validIds.contains(follower)) recipients.add(follower);
        recipients.addAll(explicit);
        Instant now = Instant.now();
        VersionRow version = new VersionRow(UUID.randomUUID().toString(), row.id(), row.latestVersionNumber() + 1,
                versionLabel.strip(), row.title(), row.summary(), row.draftBody(), row.draftLinkUrl(),
                row.draftLinkKind(), row.draftOpenapiJson(), changeSummary.strip(), actorId, now);
        documents.insertVersion(version);
        documents.bindDraftAttachments(row.id(), version.id());
        if (documents.markPublished(row.id(), revision, version.id(), version.versionNumber(), now) != 1) throw stale();
        inbox.published(actorId, projectId, row.id(), version.id(), recipients, confirm);
        audit(projectId, actorId, "DOCUMENT_PUBLISHED", version.id());
        return versionView(version);
    }
    @Transactional(readOnly = true)
    public List<VersionView> versions(String actorId, String projectId, String documentId) {
        requireReadableRow(actorId, projectId, documentId);
        return documents.versions(documentId).stream().map(this::versionView).toList();
    }
    @Transactional(readOnly = true)
    public VersionView version(String actorId, String projectId, String documentId, String versionId) {
        requireReadableRow(actorId, projectId, documentId);
        VersionRow version = documents.version(documentId, versionId);
        if (version == null) throw BusinessException.notFound();
        return versionView(version);
    }
    @Transactional(readOnly = true)
    public String exportOpenApi(String actorId, String projectId, String documentId, String versionId) {
        VersionView version = version(actorId, projectId, documentId, versionId);
        if (version.openapiJson() == null) throw BusinessException.notFound();
        return version.openapiJson();
    }
    @Transactional(readOnly = true)
    public DocumentRow requireReadableRow(String actorId, String projectId, String documentId) {
        DocumentRow row = documents.find(projectId, documentId);
        if (row == null) throw BusinessException.notFound();
        projects.requireDocumentScope(actorId, projectId, row.subsystemId(), false);
        if (row.currentVersionId() == null && !canEdit(actorId, row)) throw BusinessException.notFound();
        return row;
    }
    public DocumentRow requireEditableRow(String actorId, String projectId, String documentId, boolean lock) {
        DocumentRow row = lock ? documents.lock(projectId, documentId) : documents.find(projectId, documentId);
        if (row == null) throw BusinessException.notFound();
        var project = projects.requireDocumentScope(actorId, projectId, row.subsystemId(), true);
        if (!row.authorId().equals(actorId) && !project.roles().contains("MANAGER"))
            throw forbidden("只有资料作者或项目经理可以编辑草稿");
        return row;
    }
    public boolean canEdit(String actorId, DocumentRow row) {
        return row.authorId().equals(actorId) || projects.detail(actorId, row.projectId()).roles().contains("MANAGER");
    }
    private DocumentSummary summary(DocumentRow row, boolean editor) {
        VersionRow published = row.currentVersionId() == null ? null : documents.version(row.id(), row.currentVersionId());
        String title = editor || published == null ? row.title() : published.title();
        String summary = editor || published == null ? row.summary() : published.summary();
        return new DocumentSummary(row.id(), row.projectId(), row.subsystemId(), row.type(), title, summary,
                row.authorId(), row.currentVersionId(), row.latestVersionNumber(), editor ? row.revision() : null,
                editor && row.draftDirty(), row.updatedAt());
    }
    private DraftView draftView(DocumentRow row) {
        return new DraftView(row.title(), row.summary(), row.draftBody(), row.draftLinkUrl(), row.draftLinkKind(),
                row.draftOpenapiJson(), row.revision(), documents.attachments(row.id(), null).stream()
                        .map(AttachmentView::from).toList());
    }
    private VersionView versionView(VersionRow row) {
        return new VersionView(row.id(), row.versionNumber(), row.versionLabel(), row.title(), row.summary(),
                row.body(), row.linkUrl(), row.linkKind(), row.openapiJson(), row.changeSummary(), row.publishedBy(),
                row.publishedAt(), documents.attachments(row.documentId(), row.id()).stream()
                        .map(AttachmentView::from).toList());
    }
    private static boolean canPublishType(String type, List<String> roles) {
        if (roles.contains("MANAGER")) return true;
        return switch (type) {
            case "PROTOTYPE", "UI" -> roles.contains("PRODUCT") || roles.contains("DESIGN");
            case "API" -> roles.contains("DEVELOPMENT");
            case "MARKDOWN" -> true;
            default -> false;
        };
    }
    private DraftFields fields(String type, String title, String summary, String body, String linkUrl,
            String linkKind, String openapiSource) {
        if (title == null || title.isBlank() || title.strip().length() > 200) throw invalid("TITLE_INVALID", "资料标题应为 1 至 200 个字符");
        String normalizedSummary = summary == null ? "" : summary.strip();
        if (normalizedSummary.length() > 2000) throw invalid("SUMMARY_INVALID", "资料摘要不能超过 2000 个字符");
        String normalizedBody = body == null ? "" : body;
        if (normalizedBody.length() > 200_000) throw invalid("BODY_TOO_LARGE", "资料正文不能超过 20 万字符");
        String normalizedLink = linkUrl == null || linkUrl.isBlank() ? null : linkUrl.strip();
        if (normalizedLink != null) {
            if (normalizedLink.length() > 2000 || linkKind == null || !Set.of("FIXED", "LIVE").contains(linkKind))
                throw invalid("LINK_INVALID", "请填写有效链接及固定/实时链接类型");
            try {
                URI uri = URI.create(normalizedLink);
                if (uri.getScheme() == null || !Set.of("http", "https").contains(uri.getScheme())
                        || uri.getHost() == null || uri.getUserInfo() != null)
                    throw invalid("LINK_INVALID", "只支持不含登录凭据的 HTTP/HTTPS 链接");
            } catch (IllegalArgumentException ex) { throw invalid("LINK_INVALID", "链接格式不正确"); }
        } else if (linkKind != null && !linkKind.isBlank()) throw invalid("LINK_INVALID", "未填写链接时无需选择链接类型");
        if (!type.equals("API") && openapiSource != null && !openapiSource.isBlank())
            throw invalid("OPENAPI_INVALID", "只有接口资料可以导入 OpenAPI 契约");
        String contract = type.equals("API") ? openApi.normalize(openapiSource) : null;
        return new DraftFields(title.strip(), normalizedSummary, normalizedBody, normalizedLink,
                normalizedLink == null ? null : linkKind, contract);
    }
    public static Set<String> checkedRecipients(List<String> requested, Set<String> allowed) {
        if (requested == null) return Set.of();
        if (requested.size() > 100) throw invalid("RECIPIENTS_INVALID", "收件人过多");
        Set<String> ids = new LinkedHashSet<>(requested);
        if (ids.size() != requested.size() || !allowed.containsAll(ids))
            throw invalid("RECIPIENTS_INVALID", "收件人必须具有当前资料的访问权限");
        return ids;
    }
    public void audit(String projectId, String actorId, String action, String targetId) {
        documents.audit(UUID.randomUUID().toString(), projectId, actorId, action, targetId, Instant.now());
    }
    private static BusinessException invalid(String code, String message) {
        return new BusinessException(HttpStatus.BAD_REQUEST, code, message);
    }
    private static BusinessException forbidden(String message) {
        return new BusinessException(HttpStatus.FORBIDDEN, "DOCUMENT_WRITE_DENIED", message);
    }
    private static BusinessException stale() {
        return new BusinessException(HttpStatus.CONFLICT, "STALE_DOCUMENT", "草稿已变化，请刷新后重试");
    }
    private record DraftFields(String title, String summary, String body, String linkUrl, String linkKind, String openApiJson) {}
    public record DocumentSummary(String id, String projectId, String subsystemId, String type, String title,
            String summary, String authorId, String currentVersionId, int latestVersionNumber, Long revision,
            boolean draftDirty, Instant updatedAt) {}
    public record AttachmentView(String id, String fileName, String mimeType, long byteSize, String sha256,
            Instant createdAt) {
        public static AttachmentView from(DocumentRepository.AttachmentRow row) {
            return new AttachmentView(row.id(), row.fileName(), row.mimeType(), row.byteSize(), row.sha256(), row.createdAt());
        }
    }
    public record DraftView(String title, String summary, String body, String linkUrl, String linkKind,
            String openapiJson, long revision, List<AttachmentView> attachments) {}
    public record VersionView(String id, int versionNumber, String versionLabel, String title, String summary,
            String body, String linkUrl, String linkKind, String openapiJson, String changeSummary,
            String publishedBy, Instant publishedAt, List<AttachmentView> attachments) {}
    public record DocumentDetail(DocumentSummary document, VersionView currentVersion, DraftView draft,
            boolean following) {}
}
