package com.teamsync.collaboration.application;

import com.teamsync.collaboration.persistence.InboxRepository;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.api.PageResult;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.time.Instant;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;

@Service
public class InboxService {
    private final InboxRepository inbox;
    private final IdentityService identities;
    public InboxService(InboxRepository inbox, IdentityService identities) {
        this.inbox = inbox; this.identities = identities;
    }
    @Transactional(readOnly = true)
    public PageResult<NotificationView> notifications(String userId, int page, int size) {
        identities.view(userId);
        return new PageResult<>(inbox.notifications(userId, size, (page - 1) * size).stream()
                .map(NotificationView::from).toList(),
                inbox.countNotifications(userId), page, size);
    }
    @Transactional(readOnly = true)
    public PageResult<TodoView> todos(String userId, String status, int page, int size) {
        identities.view(userId);
        if (status != null && !Set.of("OPEN", "DONE", "CANCELLED").contains(status)) throw BusinessException.notFound();
        return new PageResult<>(inbox.todos(userId, status, size, (page - 1) * size).stream()
                .map(TodoView::from).toList(),
                inbox.countTodos(userId, status), page, size);
    }
    @Transactional(readOnly = true)
    public Counts counts(String userId) {
        identities.view(userId);
        return new Counts(inbox.countUnread(userId), inbox.countTodos(userId, "OPEN"),
                inbox.countWorkUnread(userId), inbox.countScheduleUnread(userId));
    }
    @Transactional(readOnly = true)
    public PageResult<WorkNotificationView> workNotifications(String userId, int page, int size) {
        identities.view(userId);
        return new PageResult<>(inbox.workNotifications(userId, size, (page - 1) * size).stream()
                .map(WorkNotificationView::from).toList(), inbox.countWorkNotifications(userId), page, size);
    }
    @Transactional(readOnly = true)
    public PageResult<ScheduleNotificationView> scheduleNotifications(String userId, int page, int size) {
        identities.view(userId);
        return new PageResult<>(inbox.scheduleNotifications(userId, size, (page - 1) * size).stream()
                .map(ScheduleNotificationView::from).toList(), inbox.countScheduleNotifications(userId), page, size);
    }
    @Transactional
    public void markRead(String userId, String notificationId) {
        identities.view(userId);
        if (inbox.notification(userId, notificationId) == null) throw BusinessException.notFound();
        inbox.markRead(userId, notificationId, Instant.now());
    }
    @Transactional
    public void markWorkRead(String userId, String notificationId) {
        identities.view(userId);
        if (inbox.workNotification(userId, notificationId) == null) throw BusinessException.notFound();
        inbox.markWorkRead(userId, notificationId, Instant.now());
    }
    @Transactional
    public void markScheduleRead(String userId, String notificationId) {
        identities.view(userId);
        if (inbox.scheduleNotification(userId, notificationId) == null) throw BusinessException.notFound();
        inbox.markScheduleRead(userId, notificationId, Instant.now());
    }
    @Transactional
    public void completeTodo(String userId, String todoId) {
        identities.view(userId);
        if (inbox.todo(userId, todoId) == null) throw BusinessException.notFound();
        inbox.completeTodo(userId, todoId, Instant.now());
    }
    @Transactional
    public void published(String actorId, String projectId, String documentId, String versionId,
            Set<String> recipients, Set<String> confirmUsers) {
        Set<String> everyone = new LinkedHashSet<>(recipients);
        everyone.addAll(confirmUsers);
        everyone.remove(actorId);
        Instant now = Instant.now();
        for (String userId : everyone) {
            inbox.insertNotification(UUID.randomUUID().toString(), userId, projectId, documentId, versionId,
                    null, "PUBLISHED", versionId, now);
        }
        for (String userId : confirmUsers) {
            if (!userId.equals(actorId)) inbox.insertTodo(UUID.randomUUID().toString(), userId, projectId,
                    documentId, versionId, null, "VERSION_CONFIRM", versionId, now);
        }
    }
    @Transactional
    public void commented(String actorId, String projectId, String documentId, String versionId, String commentId,
            Set<String> mentions, String replyAuthorId) {
        Set<String> everyone = new LinkedHashSet<>(mentions);
        if (replyAuthorId != null) everyone.add(replyAuthorId);
        everyone.remove(actorId);
        Instant now = Instant.now();
        for (String userId : everyone) {
            boolean mentioned = mentions.contains(userId);
            inbox.insertNotification(UUID.randomUUID().toString(), userId, projectId, documentId, versionId,
                    commentId, mentioned ? "MENTION" : "REPLY", commentId, now);
            if (mentioned) inbox.insertTodo(UUID.randomUUID().toString(), userId, projectId, documentId,
                    versionId, commentId, "MENTION", commentId, now);
        }
    }
    public record Counts(long unreadNotifications, long openTodos, long unreadWorkNotifications,
            long unreadScheduleNotifications) {}
    public record ScheduleNotificationView(String id, String projectId, String projectKey, int versionNo,
            Instant createdAt, Instant readAt) {
        static ScheduleNotificationView from(InboxRepository.ScheduleNotificationRow row) {
            return new ScheduleNotificationView(row.id(), row.projectId(), row.projectKey(), row.versionNo(),
                    row.createdAt(), row.readAt());
        }
    }
    public record WorkNotificationView(String id, String projectId, String projectKey, String itemId,
            String itemKey, String itemTitle, String itemType, String eventType, Instant createdAt, Instant readAt) {
        static WorkNotificationView from(InboxRepository.WorkNotificationRow row) {
            return new WorkNotificationView(row.id(), row.projectId(), row.projectKey(), row.itemId(),
                    row.itemKey(), row.itemTitle(), row.itemType(), row.eventType(), row.createdAt(), row.readAt());
        }
    }
    public record NotificationView(String id, String projectId, String projectKey, String documentId,
            String documentTitle, String versionId, String versionLabel, String commentId, String eventType,
            Instant createdAt, Instant readAt) {
        static NotificationView from(InboxRepository.NotificationRow row) {
            return new NotificationView(row.id(), row.projectId(), row.projectKey(), row.documentId(),
                    row.documentTitle(), row.versionId(), row.versionLabel(), row.commentId(), row.eventType(),
                    row.createdAt(), row.readAt());
        }
    }
    public record TodoView(String id, String projectId, String projectKey, String documentId, String documentTitle,
            String versionId, String versionLabel, String commentId, String kind, String status,
            Instant createdAt, Instant completedAt) {
        static TodoView from(InboxRepository.TodoRow row) {
            return new TodoView(row.id(), row.projectId(), row.projectKey(), row.documentId(), row.documentTitle(),
                    row.versionId(), row.versionLabel(), row.commentId(), row.kind(), row.status(),
                    row.createdAt(), row.completedAt());
        }
    }
}
