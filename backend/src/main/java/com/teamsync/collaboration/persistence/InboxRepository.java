package com.teamsync.collaboration.persistence;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;

@Repository
public class InboxRepository {
    private final JdbcTemplate jdbc;
    public InboxRepository(JdbcTemplate jdbc) { this.jdbc = jdbc; }

    public record NotificationRow(String id, String projectId, String projectKey, String documentId,
            String documentTitle, String versionId, String versionLabel, String commentId, String eventType,
            Instant createdAt, Instant readAt) {}
    public record TodoRow(String id, String projectId, String projectKey, String documentId, String documentTitle,
            String versionId, String versionLabel, String commentId, String kind, String status,
            Instant createdAt, Instant completedAt) {}
    public record WorkNotificationRow(String id, String projectId, String projectKey, String itemId,
            String itemKey, String itemTitle, String itemType, String eventType, Instant createdAt, Instant readAt) {}
    public record ScheduleNotificationRow(String id, String projectId, String projectKey, int versionNo,
            Instant createdAt, Instant readAt) {}
    private static Instant instant(ResultSet rs, String column) throws SQLException {
        Timestamp value = rs.getTimestamp(column);
        return value == null ? null : value.toInstant();
    }
    private static final RowMapper<NotificationRow> NOTIFICATION = (rs, row) -> new NotificationRow(
            rs.getString("id"), rs.getString("project_id"), rs.getString("project_key"), rs.getString("document_id"),
            rs.getString("document_title"), rs.getString("version_id"), rs.getString("version_label"),
            rs.getString("comment_id"), rs.getString("event_type"), instant(rs, "created_at"), instant(rs, "read_at"));
    private static final RowMapper<TodoRow> TODO = (rs, row) -> new TodoRow(
            rs.getString("id"), rs.getString("project_id"), rs.getString("project_key"), rs.getString("document_id"),
            rs.getString("document_title"), rs.getString("version_id"), rs.getString("version_label"),
            rs.getString("comment_id"), rs.getString("kind"), rs.getString("status"),
            instant(rs, "created_at"), instant(rs, "completed_at"));
    private static final RowMapper<WorkNotificationRow> WORK_NOTIFICATION = (rs, row) -> new WorkNotificationRow(
            rs.getString("id"), rs.getString("project_id"), rs.getString("project_key"), rs.getString("item_id"),
            rs.getString("item_key"), rs.getString("item_title"), rs.getString("item_type"),
            rs.getString("event_type"), instant(rs, "created_at"), instant(rs, "read_at"));
    private static final RowMapper<ScheduleNotificationRow> SCHEDULE_NOTIFICATION = (rs, row) ->
            new ScheduleNotificationRow(rs.getString("id"), rs.getString("project_id"),
                    rs.getString("project_key"), rs.getInt("version_no"), instant(rs, "created_at"),
                    instant(rs, "read_at"));
    private static final String NOTIFICATION_SCOPE = """
        FROM ts_notification n
        JOIN ts_document d ON d.id=n.document_id AND d.project_id=n.project_id
        JOIN ts_project p ON p.id=n.project_id
        JOIN ts_document_version v ON v.id=n.version_id AND v.document_id=d.id
        JOIN ts_project_member pm ON pm.project_id=d.project_id AND pm.user_id=?
        LEFT JOIN ts_subsystem s ON s.project_id=d.project_id AND s.id=d.subsystem_id
        LEFT JOIN ts_subsystem_member sm ON sm.project_id=d.project_id AND sm.subsystem_id=d.subsystem_id AND sm.user_id=?
        WHERE n.user_id=? AND (d.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)
        """;
    private static final String TODO_SCOPE = """
        FROM ts_todo t
        JOIN ts_document d ON d.id=t.document_id AND d.project_id=t.project_id
        JOIN ts_project p ON p.id=t.project_id
        JOIN ts_document_version v ON v.id=t.version_id AND v.document_id=d.id
        JOIN ts_project_member pm ON pm.project_id=d.project_id AND pm.user_id=?
        LEFT JOIN ts_subsystem s ON s.project_id=d.project_id AND s.id=d.subsystem_id
        LEFT JOIN ts_subsystem_member sm ON sm.project_id=d.project_id AND sm.subsystem_id=d.subsystem_id AND sm.user_id=?
        WHERE t.user_id=? AND (d.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)
        """;
    private static final String WORK_SCOPE = """
        FROM ts_work_notification n
        JOIN ts_work_item w ON w.id=n.item_id AND w.project_id=n.project_id
        JOIN ts_project p ON p.id=n.project_id
        JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=?
        LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id
        LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=?
        WHERE n.user_id=? AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)
        """;
    private static final String SCHEDULE_SCOPE = """
        FROM ts_schedule_notification n
        JOIN ts_project p ON p.id=n.project_id
        JOIN ts_project_member pm ON pm.project_id=n.project_id AND pm.user_id=?
        WHERE n.user_id=?
        """;
    public List<NotificationRow> notifications(String userId, int limit, int offset) {
        return jdbc.query("""
            SELECT n.*,p.project_key,v.title AS document_title,v.version_label
            """ + NOTIFICATION_SCOPE + " ORDER BY n.created_at DESC,n.id DESC LIMIT ? OFFSET ?",
                NOTIFICATION, userId, userId, userId, limit, offset);
    }
    public long countNotifications(String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) " + NOTIFICATION_SCOPE, Long.class, userId, userId, userId);
    }
    public long countUnread(String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) " + NOTIFICATION_SCOPE + " AND n.read_at IS NULL",
                Long.class, userId, userId, userId);
    }
    public NotificationRow notification(String userId, String id) {
        List<NotificationRow> rows = jdbc.query("SELECT n.*,p.project_key,v.title AS document_title,v.version_label "
                + NOTIFICATION_SCOPE + " AND n.id=?", NOTIFICATION, userId, userId, userId, id);
        return rows.isEmpty() ? null : rows.getFirst();
    }
    public void markRead(String userId, String id, Instant now) {
        jdbc.update("UPDATE ts_notification SET read_at=? WHERE id=? AND user_id=? AND read_at IS NULL",
                Timestamp.from(now), id, userId);
    }
    public List<TodoRow> todos(String userId, String status, int limit, int offset) {
        return jdbc.query("SELECT t.*,p.project_key,v.title AS document_title,v.version_label "
                + TODO_SCOPE + (status == null ? "" : " AND t.status=?")
                + " ORDER BY t.created_at DESC,t.id DESC LIMIT ? OFFSET ?", TODO,
                status == null ? new Object[]{userId, userId, userId, limit, offset}
                        : new Object[]{userId, userId, userId, status, limit, offset});
    }
    public long countTodos(String userId, String status) {
        return jdbc.queryForObject("SELECT COUNT(*) " + TODO_SCOPE + (status == null ? "" : " AND t.status=?"),
                Long.class, status == null ? new Object[]{userId, userId, userId}
                        : new Object[]{userId, userId, userId, status});
    }
    public TodoRow todo(String userId, String id) {
        List<TodoRow> rows = jdbc.query("SELECT t.*,p.project_key,v.title AS document_title,v.version_label "
                + TODO_SCOPE + " AND t.id=?", TODO, userId, userId, userId, id);
        return rows.isEmpty() ? null : rows.getFirst();
    }
    public void completeTodo(String userId, String id, Instant now) {
        jdbc.update("UPDATE ts_todo SET status='DONE',completed_at=? WHERE id=? AND user_id=? AND status='OPEN'",
                Timestamp.from(now), id, userId);
    }
    public void insertNotification(String id, String userId, String projectId, String documentId, String versionId,
            String commentId, String eventType, String sourceId, Instant now) {
        jdbc.update("""
            INSERT INTO ts_notification(id,user_id,project_id,document_id,version_id,comment_id,event_type,source_id,created_at,read_at)
            VALUES(?,?,?,?,?,?,?,?,?,NULL)
            """, id, userId, projectId, documentId, versionId, commentId, eventType, sourceId, Timestamp.from(now));
    }
    public void insertTodo(String id, String userId, String projectId, String documentId, String versionId,
            String commentId, String kind, String sourceId, Instant now) {
        jdbc.update("""
            INSERT INTO ts_todo(id,user_id,project_id,document_id,version_id,comment_id,kind,source_id,status,created_at,completed_at)
            VALUES(?,?,?,?,?,?,?,?,'OPEN',?,NULL)
            """, id, userId, projectId, documentId, versionId, commentId, kind, sourceId, Timestamp.from(now));
    }
    public List<WorkNotificationRow> workNotifications(String userId, int limit, int offset) {
        return jdbc.query("SELECT n.*,p.project_key,w.item_key,w.title AS item_title,w.type AS item_type "
                + WORK_SCOPE + " ORDER BY n.created_at DESC,n.id DESC LIMIT ? OFFSET ?", WORK_NOTIFICATION,
                userId, userId, userId, limit, offset);
    }
    public long countWorkNotifications(String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) " + WORK_SCOPE, Long.class, userId, userId, userId);
    }
    public long countWorkUnread(String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) " + WORK_SCOPE + " AND n.read_at IS NULL",
                Long.class, userId, userId, userId);
    }
    public WorkNotificationRow workNotification(String userId, String id) {
        List<WorkNotificationRow> rows = jdbc.query("SELECT n.*,p.project_key,w.item_key,w.title AS item_title,w.type AS item_type "
                + WORK_SCOPE + " AND n.id=?", WORK_NOTIFICATION, userId, userId, userId, id);
        return rows.isEmpty() ? null : rows.getFirst();
    }
    public void markWorkRead(String userId, String id, Instant now) {
        jdbc.update("UPDATE ts_work_notification SET read_at=? WHERE id=? AND user_id=? AND read_at IS NULL",
                Timestamp.from(now), id, userId);
    }
    public List<ScheduleNotificationRow> scheduleNotifications(String userId, int limit, int offset) {
        return jdbc.query("SELECT n.*,p.project_key " + SCHEDULE_SCOPE
                + " ORDER BY n.created_at DESC,n.id DESC LIMIT ? OFFSET ?", SCHEDULE_NOTIFICATION,
                userId, userId, limit, offset);
    }
    public long countScheduleNotifications(String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) " + SCHEDULE_SCOPE, Long.class, userId, userId);
    }
    public long countScheduleUnread(String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) " + SCHEDULE_SCOPE + " AND n.read_at IS NULL",
                Long.class, userId, userId);
    }
    public ScheduleNotificationRow scheduleNotification(String userId, String id) {
        List<ScheduleNotificationRow> rows = jdbc.query("SELECT n.*,p.project_key " + SCHEDULE_SCOPE
                + " AND n.id=?", SCHEDULE_NOTIFICATION, userId, userId, id);
        return rows.isEmpty() ? null : rows.getFirst();
    }
    public void markScheduleRead(String userId, String id, Instant now) {
        jdbc.update("UPDATE ts_schedule_notification SET read_at=? WHERE id=? AND user_id=? AND read_at IS NULL",
                Timestamp.from(now), id, userId);
    }
}
