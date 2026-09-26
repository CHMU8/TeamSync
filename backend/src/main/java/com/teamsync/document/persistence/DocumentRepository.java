package com.teamsync.document.persistence;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.List;

@Repository
public class DocumentRepository {
    private final JdbcTemplate jdbc;
    public DocumentRepository(JdbcTemplate jdbc) { this.jdbc = jdbc; }

    public record DocumentRow(String id, String projectId, String subsystemId, String type, String title,
            String summary, String draftBody, String draftLinkUrl, String draftLinkKind, String draftOpenapiJson,
            String authorId, long revision, int latestVersionNumber, String currentVersionId, boolean draftDirty,
            Instant createdAt, Instant updatedAt) {}
    public record VersionRow(String id, String documentId, int versionNumber, String versionLabel, String title,
            String summary, String body, String linkUrl, String linkKind, String openapiJson, String changeSummary,
            String publishedBy, Instant publishedAt) {}
    public record AttachmentRow(String id, String documentId, String versionId, String fileName, String mimeType,
            long byteSize, String sha256, String storageKey, String uploadedBy, Instant createdAt) {}
    public record CommentRow(String id, String documentId, String versionId, String parentId, Integer anchorLine,
            String authorId, String authorName, String body, String requestKey, String requestHash,
            boolean resolved, Instant createdAt) {}

    private static Instant instant(ResultSet rs, String column) throws SQLException {
        Timestamp value = rs.getTimestamp(column);
        return value == null ? null : value.toInstant();
    }
    private static final RowMapper<DocumentRow> DOCUMENT = (rs, row) -> new DocumentRow(
            rs.getString("id"), rs.getString("project_id"), rs.getString("subsystem_id"), rs.getString("type"),
            rs.getString("title"), rs.getString("summary"), rs.getString("draft_body"), rs.getString("draft_link_url"),
            rs.getString("draft_link_kind"), rs.getString("draft_openapi_json"), rs.getString("author_id"),
            rs.getLong("revision"), rs.getInt("latest_version_number"), rs.getString("current_version_id"),
            rs.getBoolean("draft_dirty"), instant(rs, "created_at"), instant(rs, "updated_at"));
    private static final RowMapper<VersionRow> VERSION = (rs, row) -> new VersionRow(
            rs.getString("id"), rs.getString("document_id"), rs.getInt("version_number"), rs.getString("version_label"),
            rs.getString("title"), rs.getString("summary"), rs.getString("body"), rs.getString("link_url"),
            rs.getString("link_kind"), rs.getString("openapi_json"), rs.getString("change_summary"),
            rs.getString("published_by"), instant(rs, "published_at"));
    private static final RowMapper<AttachmentRow> ATTACHMENT = (rs, row) -> new AttachmentRow(
            rs.getString("id"), rs.getString("document_id"), rs.getString("version_id"), rs.getString("file_name"),
            rs.getString("mime_type"), rs.getLong("byte_size"), rs.getString("sha256"), rs.getString("storage_key"),
            rs.getString("uploaded_by"), instant(rs, "created_at"));
    private static final RowMapper<CommentRow> COMMENT = (rs, row) -> new CommentRow(
            rs.getString("id"), rs.getString("document_id"), rs.getString("version_id"), rs.getString("parent_id"),
            (Integer) rs.getObject("anchor_line"), rs.getString("author_id"), rs.getString("author_name"),
            rs.getString("body"), rs.getString("request_key"), rs.getString("request_hash"),
            rs.getBoolean("resolved"), instant(rs, "created_at"));

    private static final String DOCUMENT_VISIBILITY = """
        FROM ts_document d
        JOIN ts_project_member pm ON pm.project_id=d.project_id AND pm.user_id=?
        LEFT JOIN ts_subsystem s ON s.project_id=d.project_id AND s.id=d.subsystem_id
        LEFT JOIN ts_subsystem_member sm ON sm.project_id=d.project_id AND sm.subsystem_id=d.subsystem_id AND sm.user_id=?
        WHERE d.project_id=? AND (d.subsystem_id IS NULL OR s.restricted=FALSE OR sm.user_id IS NOT NULL)
          AND (d.current_version_id IS NOT NULL OR d.author_id=? OR EXISTS (
            SELECT 1 FROM ts_project_role r WHERE r.project_id=d.project_id AND r.user_id=? AND r.role_code='MANAGER'))
        """;
    public List<DocumentRow> listVisible(String projectId, String userId, int limit, int offset) {
        return jdbc.query("SELECT d.* " + DOCUMENT_VISIBILITY + " ORDER BY d.updated_at DESC, d.id ASC LIMIT ? OFFSET ?",
                DOCUMENT, userId, userId, projectId, userId, userId, limit, offset);
    }
    public long countVisible(String projectId, String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) " + DOCUMENT_VISIBILITY, Long.class,
                userId, userId, projectId, userId, userId);
    }
    public DocumentRow find(String projectId, String documentId) {
        return first(jdbc.query("SELECT * FROM ts_document WHERE project_id=? AND id=?", DOCUMENT, projectId, documentId));
    }
    public DocumentRow lock(String projectId, String documentId) {
        return first(jdbc.query("SELECT * FROM ts_document WHERE project_id=? AND id=? FOR UPDATE", DOCUMENT, projectId, documentId));
    }
    public void insert(DocumentRow document) {
        jdbc.update("""
            INSERT INTO ts_document(id,project_id,subsystem_id,type,title,summary,draft_body,draft_link_url,draft_link_kind,
              draft_openapi_json,author_id,revision,latest_version_number,current_version_id,draft_dirty,created_at,updated_at)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
            """, document.id(), document.projectId(), document.subsystemId(), document.type(), document.title(),
                document.summary(), document.draftBody(), document.draftLinkUrl(), document.draftLinkKind(),
                document.draftOpenapiJson(), document.authorId(), document.revision(), document.latestVersionNumber(),
                document.currentVersionId(), document.draftDirty(), Timestamp.from(document.createdAt()),
                Timestamp.from(document.updatedAt()));
    }
    public int updateDraft(String id, long revision, String title, String summary, String body, String linkUrl,
            String linkKind, String openapiJson, Instant now) {
        return jdbc.update("""
            UPDATE ts_document SET title=?,summary=?,draft_body=?,draft_link_url=?,draft_link_kind=?,draft_openapi_json=?,
              revision=revision+1,draft_dirty=TRUE,updated_at=? WHERE id=? AND revision=?
            """, title, summary, body, linkUrl, linkKind, openapiJson, Timestamp.from(now), id, revision);
    }
    public int touchDraft(String id, long revision, Instant now) {
        return jdbc.update("UPDATE ts_document SET revision=revision+1,draft_dirty=TRUE,updated_at=? WHERE id=? AND revision=?",
                Timestamp.from(now), id, revision);
    }
    public int markPublished(String id, long revision, String versionId, int versionNumber, Instant now) {
        return jdbc.update("""
            UPDATE ts_document SET current_version_id=?,latest_version_number=?,draft_dirty=FALSE,
              revision=revision+1,updated_at=? WHERE id=? AND revision=?
            """, versionId, versionNumber, Timestamp.from(now), id, revision);
    }
    public void insertVersion(VersionRow version) {
        jdbc.update("""
            INSERT INTO ts_document_version(id,document_id,version_number,version_label,title,summary,body,link_url,
              link_kind,openapi_json,change_summary,published_by,published_at)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
            """, version.id(), version.documentId(), version.versionNumber(), version.versionLabel(), version.title(),
                version.summary(), version.body(), version.linkUrl(), version.linkKind(), version.openapiJson(),
                version.changeSummary(), version.publishedBy(), Timestamp.from(version.publishedAt()));
    }
    public VersionRow version(String documentId, String versionId) {
        return first(jdbc.query("SELECT * FROM ts_document_version WHERE document_id=? AND id=?", VERSION,
                documentId, versionId));
    }
    public List<VersionRow> versions(String documentId) {
        return jdbc.query("SELECT * FROM ts_document_version WHERE document_id=? ORDER BY version_number DESC", VERSION, documentId);
    }
    public AttachmentRow attachment(String documentId, String attachmentId) {
        return first(jdbc.query("SELECT * FROM ts_document_attachment WHERE document_id=? AND id=?", ATTACHMENT,
                documentId, attachmentId));
    }
    public List<AttachmentRow> attachments(String documentId, String versionId) {
        return versionId == null
                ? jdbc.query("SELECT * FROM ts_document_attachment WHERE document_id=? AND version_id IS NULL ORDER BY created_at,id", ATTACHMENT, documentId)
                : jdbc.query("SELECT * FROM ts_document_attachment WHERE document_id=? AND version_id=? ORDER BY created_at,id",
                        ATTACHMENT, documentId, versionId);
    }
    public void insertAttachment(AttachmentRow attachment) {
        jdbc.update("""
            INSERT INTO ts_document_attachment(id,document_id,version_id,file_name,mime_type,byte_size,sha256,
              storage_key,uploaded_by,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)
            """, attachment.id(), attachment.documentId(), attachment.versionId(), attachment.fileName(),
                attachment.mimeType(), attachment.byteSize(), attachment.sha256(), attachment.storageKey(),
                attachment.uploadedBy(), Timestamp.from(attachment.createdAt()));
    }
    public int bindDraftAttachments(String documentId, String versionId) {
        return jdbc.update("UPDATE ts_document_attachment SET version_id=? WHERE document_id=? AND version_id IS NULL",
                versionId, documentId);
    }
    public int deleteDraftAttachment(String documentId, String attachmentId) {
        return jdbc.update("DELETE FROM ts_document_attachment WHERE document_id=? AND id=? AND version_id IS NULL",
                documentId, attachmentId);
    }
    public boolean follows(String documentId, String userId) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM ts_document_follow WHERE document_id=? AND user_id=?",
                Long.class, documentId, userId) > 0;
    }
    public void follow(String documentId, String userId, Instant now) {
        jdbc.update("INSERT INTO ts_document_follow(document_id,user_id,created_at) VALUES(?,?,?)",
                documentId, userId, Timestamp.from(now));
    }
    public void unfollow(String documentId, String userId) {
        jdbc.update("DELETE FROM ts_document_follow WHERE document_id=? AND user_id=?", documentId, userId);
    }
    public List<String> followers(String documentId) {
        return jdbc.queryForList("SELECT user_id FROM ts_document_follow WHERE document_id=?", String.class, documentId);
    }
    public CommentRow comment(String documentId, String commentId) {
        return first(jdbc.query("""
            SELECT c.*,u.display_name AS author_name FROM ts_document_comment c JOIN ts_user u ON u.id=c.author_id
            WHERE c.document_id=? AND c.id=?
            """, COMMENT, documentId, commentId));
    }
    public CommentRow commentByRequestKey(String documentId, String authorId, String requestKey) {
        return first(jdbc.query("""
            SELECT c.*,u.display_name AS author_name FROM ts_document_comment c JOIN ts_user u ON u.id=c.author_id
            WHERE c.document_id=? AND c.author_id=? AND c.request_key=?
            """, COMMENT, documentId, authorId, requestKey));
    }
    public void insertComment(CommentRow comment) {
        jdbc.update("""
            INSERT INTO ts_document_comment(id,document_id,version_id,parent_id,anchor_line,author_id,body,
              request_key,request_hash,resolved,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)
            """, comment.id(), comment.documentId(), comment.versionId(), comment.parentId(), comment.anchorLine(),
                comment.authorId(), comment.body(), comment.requestKey(), comment.requestHash(), comment.resolved(),
                Timestamp.from(comment.createdAt()));
    }
    public List<CommentRow> comments(String documentId, String versionId, int limit, int offset) {
        return jdbc.query("""
            SELECT c.*,u.display_name AS author_name FROM ts_document_comment c JOIN ts_user u ON u.id=c.author_id
            WHERE c.document_id=? AND c.version_id=? ORDER BY c.created_at ASC,c.id ASC LIMIT ? OFFSET ?
            """, COMMENT, documentId, versionId, limit, offset);
    }
    public long countComments(String documentId, String versionId) {
        return jdbc.queryForObject("SELECT COUNT(*) FROM ts_document_comment WHERE document_id=? AND version_id=?",
                Long.class, documentId, versionId);
    }
    public int setResolved(String documentId, String commentId, boolean resolved) {
        return jdbc.update("UPDATE ts_document_comment SET resolved=? WHERE document_id=? AND id=? AND parent_id IS NULL",
                resolved, documentId, commentId);
    }
    public void audit(String id, String projectId, String actorId, String action, String targetId, Instant now) {
        jdbc.update("INSERT INTO ts_audit_event(id,project_id,actor_id,action,target_id,created_at) VALUES(?,?,?,?,?,?)",
                id, projectId, actorId, action, targetId, Timestamp.from(now));
    }
    private static <T> T first(List<T> items) { return items.isEmpty() ? null : items.getFirst(); }
}
