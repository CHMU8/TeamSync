package com.teamsync.document.application;

import com.teamsync.collaboration.application.InboxService;
import com.teamsync.document.persistence.DocumentRepository;
import com.teamsync.document.persistence.DocumentRepository.CommentRow;
import com.teamsync.document.persistence.DocumentRepository.DocumentRow;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.project.application.ProjectService;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.api.PageResult;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Instant;
import java.util.HexFormat;
import java.util.List;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;

@Service
public class DocumentDiscussionService {
    private final DocumentRepository documents;
    private final DocumentService documentService;
    private final ProjectService projects;
    private final IdentityService identities;
    private final InboxService inbox;
    public DocumentDiscussionService(DocumentRepository documents, DocumentService documentService,
            ProjectService projects, IdentityService identities, InboxService inbox) {
        this.documents = documents; this.documentService = documentService; this.projects = projects;
        this.identities = identities; this.inbox = inbox;
    }
    @Transactional(readOnly = true)
    public List<IdentityService.AccountOption> mentionCandidates(String actorId, String projectId, String documentId) {
        DocumentRow row = documentService.requireReadableRow(actorId, projectId, documentId);
        return projects.activeScopeMembers(actorId, projectId, row.subsystemId()).stream()
                .map(m -> new IdentityService.AccountOption(m.id(), m.username(), m.displayName())).toList();
    }
    @Transactional
    public void follow(String actorId, String projectId, String documentId, boolean following) {
        identities.serializePermissionChange();
        DocumentRow row = documents.lock(projectId, documentId);
        if (row == null) throw BusinessException.notFound();
        documentService.requireReadableRow(actorId, projectId, documentId);
        if (following && !documents.follows(documentId, actorId)) documents.follow(documentId, actorId, Instant.now());
        if (!following) documents.unfollow(documentId, actorId);
    }
    @Transactional(readOnly = true)
    public PageResult<CommentView> comments(String actorId, String projectId, String documentId, String versionId,
            int page, int size) {
        DocumentRow row = documentService.requireReadableRow(actorId, projectId, documentId);
        String targetVersion = versionId == null ? row.currentVersionId() : versionId;
        if (targetVersion == null || documents.version(documentId, targetVersion) == null) throw BusinessException.notFound();
        return new PageResult<>(documents.comments(documentId, targetVersion, size, (page - 1) * size).stream()
                .map(CommentView::from).toList(), documents.countComments(documentId, targetVersion), page, size);
    }
    @Transactional
    public CommentView comment(String actorId, String projectId, String documentId, String versionId,
            String parentId, Integer anchorLine, String body, String requestKey, List<String> mentionUserIds) {
        identities.serializePermissionChange();
        DocumentRow row = documents.lock(projectId, documentId);
        if (row == null) throw BusinessException.notFound();
        projects.requireDocumentScope(actorId, projectId, row.subsystemId(), true);
        String targetVersion = versionId == null ? row.currentVersionId() : versionId;
        if (targetVersion == null || documents.version(documentId, targetVersion) == null) throw BusinessException.notFound();
        if (body == null || body.isBlank() || body.length() > 10_000)
            throw invalid("COMMENT_INVALID", "评论正文应为 1 至 10000 个字符");
        if (requestKey == null || !requestKey.matches("[A-Za-z0-9._:-]{8,64}"))
            throw invalid("REQUEST_KEY_INVALID", "请为评论提供有效的幂等键");
        if (anchorLine != null && (anchorLine < 1 || anchorLine > 100_000))
            throw invalid("ANCHOR_INVALID", "段落位置不正确");
        CommentRow parent = null;
        if (parentId != null) {
            parent = documents.comment(documentId, parentId);
            if (parent == null || parent.parentId() != null || !parent.versionId().equals(targetVersion))
                throw BusinessException.notFound();
            if (anchorLine != null) throw invalid("ANCHOR_INVALID", "回复沿用原讨论位置");
        }
        Set<String> allowed = projects.activeScopeMembers(actorId, projectId, row.subsystemId()).stream()
                .map(ProjectService.ProjectMember::id).collect(Collectors.toSet());
        Set<String> mentions = DocumentService.checkedRecipients(mentionUserIds, allowed);
        String hash = requestHash(targetVersion, parentId, anchorLine, body, mentions);
        CommentRow existing = documents.commentByRequestKey(documentId, actorId, requestKey);
        if (existing != null) {
            if (!existing.requestHash().equals(hash))
                throw new BusinessException(HttpStatus.CONFLICT, "REQUEST_KEY_REUSED", "同一幂等键不能用于不同评论");
            return CommentView.from(existing);
        }
        CommentRow created = new CommentRow(UUID.randomUUID().toString(), documentId, targetVersion, parentId,
                anchorLine, actorId, identities.view(actorId).displayName(), body.strip(), requestKey, hash,
                false, Instant.now());
        documents.insertComment(created);
        String replyAuthor = parent != null && allowed.contains(parent.authorId()) ? parent.authorId() : null;
        inbox.commented(actorId, projectId, documentId, targetVersion, created.id(), mentions, replyAuthor);
        documentService.audit(projectId, actorId, "DOCUMENT_COMMENTED", created.id());
        return CommentView.from(created);
    }
    @Transactional
    public CommentView resolve(String actorId, String projectId, String documentId, String commentId, boolean resolved) {
        identities.serializePermissionChange();
        DocumentRow row = documents.lock(projectId, documentId);
        if (row == null) throw BusinessException.notFound();
        var project = projects.requireDocumentScope(actorId, projectId, row.subsystemId(), true);
        CommentRow comment = documents.comment(documentId, commentId);
        if (comment == null || comment.parentId() != null) throw BusinessException.notFound();
        if (!comment.authorId().equals(actorId) && !project.roles().contains("MANAGER"))
            throw new BusinessException(HttpStatus.FORBIDDEN, "COMMENT_RESOLVE_DENIED", "只有讨论发起人或项目经理可以处理讨论");
        documents.setResolved(documentId, commentId, resolved);
        documentService.audit(projectId, actorId, resolved ? "COMMENT_RESOLVED" : "COMMENT_REOPENED", commentId);
        return CommentView.from(documents.comment(documentId, commentId));
    }
    private static String requestHash(String versionId, String parentId, Integer anchorLine, String body, Set<String> mentions) {
        try {
            String text = String.join("\u0000", versionId, Objects.toString(parentId, ""),
                    Objects.toString(anchorLine, ""), body.strip(), mentions.stream().sorted().collect(Collectors.joining(",")));
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(text.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException ex) { throw new IllegalStateException(ex); }
    }
    private static BusinessException invalid(String code, String message) {
        return new BusinessException(HttpStatus.BAD_REQUEST, code, message);
    }
    public record CommentView(String id, String documentId, String versionId, String parentId, Integer anchorLine,
            String authorId, String authorName, String body, boolean resolved, Instant createdAt) {
        static CommentView from(CommentRow row) {
            return new CommentView(row.id(), row.documentId(), row.versionId(), row.parentId(), row.anchorLine(),
                    row.authorId(), row.authorName(), row.body(), row.resolved(), row.createdAt());
        }
    }
}
