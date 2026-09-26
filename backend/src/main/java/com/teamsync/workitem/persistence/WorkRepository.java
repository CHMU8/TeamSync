package com.teamsync.workitem.persistence;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import java.math.BigDecimal;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.time.LocalDate;
import java.util.ArrayList;
import java.util.List;

@Repository
public class WorkRepository {
    private final JdbcTemplate jdbc;
    public WorkRepository(JdbcTemplate jdbc) { this.jdbc = jdbc; }

    public record WorkRow(String id, String projectId, String subsystemId, int serialNo, String itemKey,
            String type, String title, String description, String acceptanceCriteria, String status, int priority,
            String severity, String ownerId, String reviewerId, String reporterId, String parentId,
            String duplicateOf, LocalDate targetDate, String targetVersion,
            BigDecimal estimatedHours, boolean blocked,
            String blockReason, String detectedVersion, String environment, String stepsToReproduce,
            String expectedResult, String actualResult, String frequency, String fixSummary, String fixVersion,
            String verificationNote, String dispositionType, String dispositionReason, long revision, Instant createdAt,
            Instant updatedAt, Instant statusChangedAt) {}
    public record EventRow(String id, String itemId, String actorId, String actorName, String action,
            String fromStatus, String toStatus, String note, Instant createdAt) {}
    public record DocumentLink(String documentId, String versionId, String versionLabel, String title,
            int versionNumber, int latestVersionNumber) {}
    public record AttachmentRow(String id, String projectId, String itemId, String fileName, String mimeType,
            long byteSize, String sha256, String storageKey, String uploadedBy, Instant createdAt) {}
    public record CommentRow(String id, String itemId, String parentId, String authorId, String authorName,
            String body, String requestKey, String requestHash, Instant createdAt) {}

    private static Instant instant(ResultSet rs, String column) throws SQLException {
        Timestamp value = rs.getTimestamp(column);
        return value == null ? null : value.toInstant();
    }
    private static final RowMapper<WorkRow> WORK = (rs, row) -> new WorkRow(
            rs.getString("id"), rs.getString("project_id"), rs.getString("subsystem_id"),
            rs.getInt("serial_no"), rs.getString("item_key"), rs.getString("type"), rs.getString("title"),
            rs.getString("description"), rs.getString("acceptance_criteria"), rs.getString("status"),
            rs.getInt("priority"), rs.getString("severity"), rs.getString("owner_id"),
            rs.getString("reviewer_id"), rs.getString("reporter_id"), rs.getString("parent_id"),
            rs.getString("duplicate_of"), rs.getObject("target_date", LocalDate.class),
            rs.getString("target_version"),
            rs.getBigDecimal("estimated_hours"), rs.getBoolean("blocked"), rs.getString("block_reason"),
            rs.getString("detected_version"), rs.getString("environment"),
            rs.getString("steps_to_reproduce"), rs.getString("expected_result"),
            rs.getString("actual_result"), rs.getString("frequency"), rs.getString("fix_summary"),
            rs.getString("fix_version"), rs.getString("verification_note"),
            rs.getString("disposition_type"), rs.getString("disposition_reason"), rs.getLong("revision"), instant(rs, "created_at"),
            instant(rs, "updated_at"), instant(rs, "status_changed_at"));
    private static final RowMapper<EventRow> EVENT = (rs, row) -> new EventRow(
            rs.getString("id"), rs.getString("item_id"), rs.getString("actor_id"),
            rs.getString("actor_name"), rs.getString("action"), rs.getString("from_status"),
            rs.getString("to_status"), rs.getString("note"), instant(rs, "created_at"));
    private static final RowMapper<DocumentLink> DOCUMENT_LINK = (rs, row) -> new DocumentLink(
            rs.getString("document_id"), rs.getString("version_id"), rs.getString("version_label"),
            rs.getString("title"), rs.getInt("version_number"), rs.getInt("latest_version_number"));
    private static final RowMapper<AttachmentRow> ATTACHMENT = (rs, row) -> new AttachmentRow(
            rs.getString("id"), rs.getString("project_id"), rs.getString("item_id"),
            rs.getString("file_name"), rs.getString("mime_type"), rs.getLong("byte_size"),
            rs.getString("sha256"), rs.getString("storage_key"), rs.getString("uploaded_by"),
            instant(rs, "created_at"));
    private static final RowMapper<CommentRow> COMMENT = (rs, row) -> new CommentRow(
            rs.getString("id"), rs.getString("item_id"), rs.getString("parent_id"),
            rs.getString("author_id"), rs.getString("author_name"), rs.getString("body"),
            rs.getString("request_key"), rs.getString("request_hash"), instant(rs, "created_at"));
    private static <T> T first(List<T> rows) { return rows.isEmpty() ? null : rows.getFirst(); }

    public WorkRow find(String projectId, String itemId) {
        return first(jdbc.query("SELECT * FROM ts_work_item WHERE project_id=? AND id=?", WORK, projectId, itemId));
    }
    public List<WorkRow> children(String projectId, String parentId) {
        return jdbc.query("SELECT * FROM ts_work_item WHERE project_id=? AND parent_id=? ORDER BY serial_no",
                WORK, projectId, parentId);
    }
    public WorkRow lock(String projectId, String itemId) {
        return first(jdbc.query("SELECT * FROM ts_work_item WHERE project_id=? AND id=? FOR UPDATE", WORK, projectId, itemId));
    }
    public int nextSerial(String projectId) {
        return jdbc.queryForObject("SELECT COALESCE(MAX(serial_no),0)+1 FROM ts_work_item WHERE project_id=?",
                Integer.class, projectId);
    }
    private static final String VISIBLE = """
        FROM ts_work_item w
        JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=?
        LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id
        LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=?
        WHERE w.project_id=? AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)
        """;
    private static String filtered(String type, String status, String ownerId, List<Object> args) {
        StringBuilder filter = new StringBuilder();
        if (type != null) { filter.append(" AND w.type=?"); args.add(type); }
        if (status != null) { filter.append(" AND w.status=?"); args.add(status); }
        if (ownerId != null) { filter.append(" AND w.owner_id=?"); args.add(ownerId); }
        return filter.toString();
    }
    public List<WorkRow> listVisible(String projectId, String userId, String type, String status,
            String ownerId, int limit, int offset) {
        List<Object> args = new ArrayList<>(List.of(userId, userId, projectId));
        String filters = filtered(type, status, ownerId, args);
        args.add(limit); args.add(offset);
        return jdbc.query("SELECT w.* " + VISIBLE + filters + " ORDER BY w.priority ASC,w.updated_at DESC,w.id ASC LIMIT ? OFFSET ?",
                WORK, args.toArray());
    }
    public List<WorkRow> visibleAll(String projectId, String userId) {
        return jdbc.query("SELECT w.* " + VISIBLE + " ORDER BY w.priority ASC,w.updated_at DESC,w.id ASC",
                WORK, userId, userId, projectId);
    }
    public long countVisible(String projectId, String userId, String type, String status, String ownerId) {
        List<Object> args = new ArrayList<>(List.of(userId, userId, projectId));
        return jdbc.queryForObject("SELECT COUNT(*) " + VISIBLE + filtered(type, status, ownerId, args),
                Long.class, args.toArray());
    }
    public List<WorkRow> mine(String userId, int limit, int offset) {
        return jdbc.query("""
            SELECT w.* FROM ts_work_item w
            JOIN ts_project p ON p.id=w.project_id AND p.status<>'ARCHIVED'
            JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=?
            LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id
            LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=?
            WHERE (w.owner_id=? OR (w.type='BUG' AND w.reviewer_id=? AND w.status='VERIFYING'))
              AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')
              AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)
            ORDER BY w.priority ASC,w.updated_at DESC,w.id ASC LIMIT ? OFFSET ?
            """, WORK, userId, userId, userId, userId, limit, offset);
    }
    public long countMine(String userId) {
        return jdbc.queryForObject("""
            SELECT COUNT(*) FROM ts_work_item w
            JOIN ts_project p ON p.id=w.project_id AND p.status<>'ARCHIVED'
            JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=?
            LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id
            LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=?
            WHERE (w.owner_id=? OR (w.type='BUG' AND w.reviewer_id=? AND w.status='VERIFYING'))
              AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')
              AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)
            """, Long.class, userId, userId, userId, userId);
    }
    public void insert(WorkRow row) {
        jdbc.update("""
            INSERT INTO ts_work_item(id,project_id,subsystem_id,serial_no,item_key,type,title,description,
              acceptance_criteria,status,priority,severity,owner_id,reviewer_id,reporter_id,parent_id,duplicate_of,
              target_date,target_version,estimated_hours,blocked,block_reason,detected_version,environment,steps_to_reproduce,
              expected_result,actual_result,frequency,fix_summary,fix_version,verification_note,disposition_type,disposition_reason,
              revision,created_at,updated_at,status_changed_at)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            """, row.id(), row.projectId(), row.subsystemId(), row.serialNo(), row.itemKey(), row.type(), row.title(),
                row.description(), row.acceptanceCriteria(), row.status(), row.priority(), row.severity(), row.ownerId(),
                row.reviewerId(), row.reporterId(), row.parentId(), row.duplicateOf(), row.targetDate(), row.targetVersion(), row.estimatedHours(),
                row.blocked(), row.blockReason(), row.detectedVersion(), row.environment(), row.stepsToReproduce(),
                row.expectedResult(), row.actualResult(), row.frequency(), row.fixSummary(), row.fixVersion(),
                row.verificationNote(), row.dispositionType(), row.dispositionReason(), row.revision(), Timestamp.from(row.createdAt()),
                Timestamp.from(row.updatedAt()), Timestamp.from(row.statusChangedAt()));
    }
    public int update(WorkRow row, long expectedRevision) {
        return jdbc.update("""
            UPDATE ts_work_item SET title=?,description=?,acceptance_criteria=?,priority=?,severity=?,owner_id=?,
              reviewer_id=?,parent_id=?,target_date=?,target_version=?,estimated_hours=?,detected_version=?,environment=?,
              steps_to_reproduce=?,expected_result=?,actual_result=?,frequency=?,revision=revision+1,updated_at=?
            WHERE id=? AND revision=?
            """, row.title(), row.description(), row.acceptanceCriteria(), row.priority(), row.severity(),
                row.ownerId(), row.reviewerId(), row.parentId(), row.targetDate(), row.targetVersion(), row.estimatedHours(),
                row.detectedVersion(), row.environment(), row.stepsToReproduce(), row.expectedResult(),
                row.actualResult(), row.frequency(), Timestamp.from(row.updatedAt()), row.id(), expectedRevision);
    }
    public int transition(String id, long revision, String status, String fixSummary, String fixVersion,
            String verificationNote, String dispositionType, String dispositionReason, String duplicateOf, Instant now) {
        return jdbc.update("""
            UPDATE ts_work_item SET status=?,fix_summary=?,fix_version=?,verification_note=?,disposition_type=?,disposition_reason=?,
              duplicate_of=?,revision=revision+1,updated_at=?,status_changed_at=? WHERE id=? AND revision=?
            """, status, fixSummary, fixVersion, verificationNote, dispositionType, dispositionReason, duplicateOf,
                Timestamp.from(now), Timestamp.from(now), id, revision);
    }
    public int setBlocked(String id, long revision, boolean blocked, String reason, Instant now) {
        return jdbc.update("""
            UPDATE ts_work_item SET blocked=?,block_reason=?,revision=revision+1,updated_at=?
            WHERE id=? AND revision=?
            """, blocked, reason, Timestamp.from(now), id, revision);
    }
    public int touch(String id, long revision, Instant now) {
        return jdbc.update("UPDATE ts_work_item SET revision=revision+1,updated_at=? WHERE id=? AND revision=?",
                Timestamp.from(now), id, revision);
    }
    public List<String> collaborators(String itemId) {
        return jdbc.queryForList("SELECT user_id FROM ts_work_collaborator WHERE item_id=? ORDER BY user_id",
                String.class, itemId);
    }
    public void replaceCollaborators(String itemId, List<String> ids) {
        jdbc.update("DELETE FROM ts_work_collaborator WHERE item_id=?", itemId);
        for (String id : ids) jdbc.update("INSERT INTO ts_work_collaborator(item_id,user_id) VALUES(?,?)", itemId, id);
    }
    public void event(EventRow event) {
        jdbc.update("""
            INSERT INTO ts_work_event(id,item_id,actor_id,action,from_status,to_status,note,created_at)
            VALUES(?,?,?,?,?,?,?,?)
            """, event.id(), event.itemId(), event.actorId(), event.action(), event.fromStatus(),
                event.toStatus(), event.note(), Timestamp.from(event.createdAt()));
    }
    public List<EventRow> events(String itemId) {
        return jdbc.query("""
            SELECT e.*,u.display_name AS actor_name FROM ts_work_event e JOIN ts_user u ON u.id=e.actor_id
            WHERE e.item_id=? ORDER BY e.created_at ASC,e.id ASC
            """, EVENT, itemId);
    }
    public void linkDocument(String projectId, String itemId, String documentId, String versionId,
            String actorId, Instant now) {
        jdbc.update("""
            INSERT INTO ts_work_document(project_id,item_id,document_id,version_id,created_by,created_at)
            VALUES(?,?,?,?,?,?)
            """, projectId, itemId, documentId, versionId, actorId, Timestamp.from(now));
    }
    public List<DocumentLink> documentLinks(String itemId) {
        return jdbc.query("""
            SELECT l.document_id,l.version_id,v.version_label,v.title,v.version_number,d.latest_version_number
            FROM ts_work_document l JOIN ts_document_version v ON v.id=l.version_id AND v.document_id=l.document_id
            JOIN ts_document d ON d.id=l.document_id WHERE l.item_id=? ORDER BY l.created_at ASC
            """, DOCUMENT_LINK, itemId);
    }
    public void addDependency(String projectId, String predecessorId, String successorId,
            String actorId, Instant now) {
        jdbc.update("""
            INSERT INTO ts_work_dependency(project_id,predecessor_id,successor_id,created_by,created_at)
            VALUES(?,?,?,?,?)
            """, projectId, predecessorId, successorId, actorId, Timestamp.from(now));
    }
    public List<String> predecessors(String successorId) {
        return jdbc.queryForList("SELECT predecessor_id FROM ts_work_dependency WHERE successor_id=?",
                String.class, successorId);
    }
    public List<String> successors(String predecessorId) {
        return jdbc.queryForList("SELECT successor_id FROM ts_work_dependency WHERE predecessor_id=?",
                String.class, predecessorId);
    }
    public List<String> dependents(String itemId) {
        return jdbc.queryForList("SELECT successor_id FROM ts_work_dependency WHERE predecessor_id=? ORDER BY successor_id",
                String.class, itemId);
    }
    public void insertAttachment(AttachmentRow attachment) {
        jdbc.update("""
            INSERT INTO ts_work_attachment(id,project_id,item_id,file_name,mime_type,byte_size,sha256,
              storage_key,uploaded_by,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)
            """, attachment.id(), attachment.projectId(), attachment.itemId(), attachment.fileName(),
                attachment.mimeType(), attachment.byteSize(), attachment.sha256(), attachment.storageKey(),
                attachment.uploadedBy(), Timestamp.from(attachment.createdAt()));
    }
    public AttachmentRow attachment(String itemId, String attachmentId) {
        return first(jdbc.query("SELECT * FROM ts_work_attachment WHERE item_id=? AND id=?", ATTACHMENT,
                itemId, attachmentId));
    }
    public List<AttachmentRow> attachments(String itemId) {
        return jdbc.query("SELECT * FROM ts_work_attachment WHERE item_id=? ORDER BY created_at,id", ATTACHMENT, itemId);
    }
    public CommentRow comment(String itemId, String commentId) {
        return first(jdbc.query("""
            SELECT c.*,u.display_name AS author_name FROM ts_work_comment c JOIN ts_user u ON u.id=c.author_id
            WHERE c.item_id=? AND c.id=?
            """, COMMENT, itemId, commentId));
    }
    public CommentRow commentByKey(String itemId, String actorId, String key) {
        return first(jdbc.query("""
            SELECT c.*,u.display_name AS author_name FROM ts_work_comment c JOIN ts_user u ON u.id=c.author_id
            WHERE c.item_id=? AND c.author_id=? AND c.request_key=?
            """, COMMENT, itemId, actorId, key));
    }
    public void insertComment(CommentRow comment) {
        jdbc.update("""
            INSERT INTO ts_work_comment(id,item_id,parent_id,author_id,body,request_key,request_hash,created_at)
            VALUES(?,?,?,?,?,?,?,?)
            """, comment.id(), comment.itemId(), comment.parentId(), comment.authorId(), comment.body(),
                comment.requestKey(), comment.requestHash(), Timestamp.from(comment.createdAt()));
    }
    public List<CommentRow> comments(String itemId, int limit, int offset) {
        return jdbc.query("""
            SELECT c.*,u.display_name AS author_name FROM ts_work_comment c JOIN ts_user u ON u.id=c.author_id
            WHERE c.item_id=? ORDER BY c.created_at ASC,c.id ASC LIMIT ? OFFSET ?
            """, COMMENT, itemId, limit, offset);
    }
    public long countComments(String itemId) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM ts_work_comment WHERE item_id=?", Long.class, itemId);
    }
    public void notify(String id, String userId, String projectId, String itemId,
            String eventType, String sourceId, Instant now) {
        jdbc.update("""
            INSERT INTO ts_work_notification(id,user_id,project_id,item_id,event_type,source_id,created_at,read_at)
            VALUES(?,?,?,?,?,?,?,NULL)
            """, id, userId, projectId, itemId, eventType, sourceId, Timestamp.from(now));
    }
}
