package com.teamsync.workitem.application;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.project.application.ProjectService;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.api.PageResult;
import com.teamsync.workitem.persistence.WorkRepository;
import com.teamsync.workitem.persistence.WorkRepository.CommentRow;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Instant;
import java.util.HexFormat;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Collectors;

@Service
public class WorkDiscussionService {
    private final WorkRepository work;
    private final WorkService service;
    private final ProjectService projects;
    private final IdentityService identities;
    public WorkDiscussionService(WorkRepository work, WorkService service, ProjectService projects,
            IdentityService identities) {
        this.work = work; this.service = service; this.projects = projects; this.identities = identities;
    }
    public record CommentView(String id, String itemId, String parentId, String authorId,
            String authorName, String body, Instant createdAt) {
        static CommentView from(CommentRow row) {
            return new CommentView(row.id(), row.itemId(), row.parentId(), row.authorId(),
                    row.authorName(), row.body(), row.createdAt());
        }
    }
    @Transactional(readOnly = true)
    public PageResult<CommentView> comments(String actorId, String projectId, String itemId, int page, int size) {
        service.requireReadable(actorId, projectId, itemId);
        return new PageResult<>(work.comments(itemId, size, (page - 1) * size).stream()
                .map(CommentView::from).toList(), work.countComments(itemId), page, size);
    }
    @Transactional
    public CommentView comment(String actorId, String projectId, String itemId, String parentId,
            String body, String requestKey, List<String> mentionUserIds) {
        identities.serializePermissionChange();
        var item = service.requireWritable(actorId, projectId, itemId);
        if (body == null || body.isBlank() || body.length() > 10000)
            throw new BusinessException(HttpStatus.BAD_REQUEST, "COMMENT_INVALID", "反馈内容应为 1 至 10000 个字符");
        if (requestKey == null || !requestKey.matches("[A-Za-z0-9._:-]{8,64}"))
            throw new BusinessException(HttpStatus.BAD_REQUEST, "REQUEST_KEY_INVALID", "请为反馈提供有效幂等键");
        CommentRow parent = null;
        if (parentId != null) {
            parent = work.comment(itemId, parentId);
            if (parent == null || parent.parentId() != null) throw BusinessException.notFound();
        }
        Set<String> eligible = projects.activeScopeMembers(actorId, projectId, item.subsystemId()).stream()
                .map(ProjectService.ProjectMember::id).collect(Collectors.toSet());
        Set<String> mentions = new LinkedHashSet<>(mentionUserIds == null ? List.of() : mentionUserIds);
        if (mentions.size() > 100 || (mentionUserIds != null && mentions.size() != mentionUserIds.size())
                || !eligible.containsAll(mentions))
            throw new BusinessException(HttpStatus.BAD_REQUEST, "MENTIONS_INVALID", "@ 成员必须能访问此工作项");
        String hash = hash(parentId, body, mentions);
        CommentRow existing = work.commentByKey(itemId, actorId, requestKey);
        if (existing != null) {
            if (!existing.requestHash().equals(hash))
                throw new BusinessException(HttpStatus.CONFLICT, "REQUEST_KEY_REUSED", "同一幂等键不能用于不同反馈");
            return CommentView.from(existing);
        }
        String id = UUID.randomUUID().toString();
        CommentRow created = new CommentRow(id, itemId, parentId, actorId,
                identities.view(actorId).displayName(), body.strip(), requestKey, hash, Instant.now());
        work.insertComment(created);
        Set<String> recipients = new LinkedHashSet<>(mentions);
        if (item.ownerId() != null) recipients.add(item.ownerId());
        if (item.reviewerId() != null) recipients.add(item.reviewerId());
        if (item.type().equals("BUG")) recipients.add(item.reporterId());
        if (parent != null) recipients.add(parent.authorId());
        recipients.remove(actorId);
        for (String recipient : recipients) {
            if (eligible.contains(recipient)) work.notify(UUID.randomUUID().toString(), recipient, projectId,
                    itemId, mentions.contains(recipient) ? "MENTION" : "COMMENT", id, Instant.now());
        }
        work.event(new WorkRepository.EventRow(UUID.randomUUID().toString(), itemId, actorId, "",
                "COMMENTED", item.status(), item.status(), "新增反馈", Instant.now()));
        return CommentView.from(created);
    }
    private static String hash(String parentId, String body, Set<String> mentions) {
        try {
            String source = String.join("\u0000", Objects.toString(parentId, ""), body.strip(),
                    mentions.stream().sorted().collect(Collectors.joining(",")));
            return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256")
                    .digest(source.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException ex) { throw new IllegalStateException(ex); }
    }
}
