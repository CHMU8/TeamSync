package com.teamsync.planning.persistence;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.RowMapper;
import org.springframework.stereotype.Repository;
import java.math.BigDecimal;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Timestamp;
import java.time.Instant;
import java.time.LocalDate;
import java.util.List;

@Repository
public class ScheduleRepository {
    private final JdbcTemplate jdbc;
    public ScheduleRepository(JdbcTemplate jdbc) { this.jdbc = jdbc; }

    public record Settings(BigDecimal weekdayHours, BigDecimal weekendHours, long revision) {}
    public record CapacityDay(String userId, LocalDate workDate, BigDecimal baseHours,
            BigDecimal leaveHours, BigDecimal reservedHours, long revision) {}
    public record Plan(String projectId, long draftRevision, int publishedVersion, Instant updatedAt) {}
    public record Allocation(String itemId, String userId, LocalDate workDate, BigDecimal hours) {}
    public record VisibleAllocation(String itemId, String itemKey, String title, String type, String status,
            String subsystemId, String ownerId, String userId, LocalDate workDate, BigDecimal hours) {}
    public record Version(int versionNo, String reason, String conflictReason,
            String publishedBy, Instant publishedAt) {}
    public record Dependency(String predecessorId, String successorId) {}
    private static Instant instant(ResultSet rs, String column) throws SQLException {
        Timestamp value = rs.getTimestamp(column);
        return value == null ? null : value.toInstant();
    }
    private static <T> T first(List<T> rows) { return rows.isEmpty() ? null : rows.getFirst(); }
    private static final RowMapper<Allocation> ALLOCATION = (rs, row) -> new Allocation(
            rs.getString("item_id"), rs.getString("user_id"), rs.getObject("work_date", LocalDate.class),
            rs.getBigDecimal("hours"));
    private static final RowMapper<VisibleAllocation> VISIBLE = (rs, row) -> new VisibleAllocation(
            rs.getString("item_id"), rs.getString("item_key"), rs.getString("title"), rs.getString("type"),
            rs.getString("status"), rs.getString("subsystem_id"), rs.getString("owner_id"),
            rs.getString("user_id"), rs.getObject("work_date", LocalDate.class), rs.getBigDecimal("hours"));

    public Settings settings() {
        return jdbc.queryForObject("SELECT weekday_hours,weekend_hours,revision FROM ts_schedule_settings WHERE id=1",
                (rs, row) -> new Settings(rs.getBigDecimal(1), rs.getBigDecimal(2), rs.getLong(3)));
    }
    public Settings lockSettings() {
        return jdbc.queryForObject("SELECT weekday_hours,weekend_hours,revision FROM ts_schedule_settings WHERE id=1 FOR UPDATE",
                (rs, row) -> new Settings(rs.getBigDecimal(1), rs.getBigDecimal(2), rs.getLong(3)));
    }
    public int updateSettings(BigDecimal weekday, BigDecimal weekend, long revision) {
        return jdbc.update("UPDATE ts_schedule_settings SET weekday_hours=?,weekend_hours=?,revision=revision+1 WHERE id=1 AND revision=?",
                weekday, weekend, revision);
    }
    public CapacityDay capacityDay(String userId, LocalDate date) {
        return first(jdbc.query("SELECT * FROM ts_capacity_day WHERE user_id=? AND work_date=?",
                (rs, row) -> new CapacityDay(rs.getString("user_id"), rs.getObject("work_date", LocalDate.class),
                        rs.getBigDecimal("base_hours"), rs.getBigDecimal("leave_hours"),
                        rs.getBigDecimal("reserved_hours"), rs.getLong("revision")), userId, date));
    }
    public List<CapacityDay> capacityDays(List<String> userIds, LocalDate from, LocalDate until) {
        if (userIds.isEmpty()) return List.of();
        String placeholders = String.join(",", java.util.Collections.nCopies(userIds.size(), "?"));
        Object[] args = new Object[userIds.size() + 2];
        for (int i=0; i<userIds.size(); i++) args[i] = userIds.get(i);
        args[userIds.size()] = from; args[userIds.size()+1] = until;
        return jdbc.query("SELECT * FROM ts_capacity_day WHERE user_id IN (" + placeholders + ") AND work_date>=? AND work_date<?",
                (rs, row) -> new CapacityDay(rs.getString("user_id"), rs.getObject("work_date", LocalDate.class),
                        rs.getBigDecimal("base_hours"), rs.getBigDecimal("leave_hours"),
                        rs.getBigDecimal("reserved_hours"), rs.getLong("revision")), args);
    }
    public void insertCapacityDay(String userId, LocalDate date, BigDecimal base, BigDecimal leave,
            BigDecimal reserved, String actorId, Instant now) {
        jdbc.update("INSERT INTO ts_capacity_day(user_id,work_date,base_hours,leave_hours,reserved_hours,updated_by,updated_at) VALUES(?,?,?,?,?,?,?)",
                userId, date, base, leave, reserved, actorId, Timestamp.from(now));
    }
    public int updateCapacityDay(String userId, LocalDate date, BigDecimal base, BigDecimal leave,
            BigDecimal reserved, long revision, String actorId, Instant now) {
        return jdbc.update("UPDATE ts_capacity_day SET base_hours=?,leave_hours=?,reserved_hours=?,revision=revision+1,updated_by=?,updated_at=? WHERE user_id=? AND work_date=? AND revision=?",
                base, leave, reserved, actorId, Timestamp.from(now), userId, date, revision);
    }
    public Plan plan(String projectId) {
        return first(jdbc.query("SELECT * FROM ts_schedule_plan WHERE project_id=?",
                (rs, row) -> new Plan(rs.getString("project_id"), rs.getLong("draft_revision"),
                        rs.getInt("published_version"), instant(rs, "updated_at")), projectId));
    }
    public void insertPlan(String projectId, String actorId, Instant now) {
        jdbc.update("INSERT INTO ts_schedule_plan(project_id,updated_by,updated_at) VALUES(?,?,?)",
                projectId, actorId, Timestamp.from(now));
    }
    public int touchDraft(String projectId, long revision, String actorId, Instant now) {
        return jdbc.update("UPDATE ts_schedule_plan SET draft_revision=draft_revision+1,updated_by=?,updated_at=? WHERE project_id=? AND draft_revision=?",
                actorId, Timestamp.from(now), projectId, revision);
    }
    public int setPublished(String projectId, long revision, int oldVersion, String actorId, Instant now) {
        return jdbc.update("UPDATE ts_schedule_plan SET published_version=published_version+1,updated_by=?,updated_at=? WHERE project_id=? AND draft_revision=? AND published_version=?",
                actorId, Timestamp.from(now), projectId, revision, oldVersion);
    }
    public void replaceDraftAllocation(String projectId, Allocation allocation) {
        jdbc.update("DELETE FROM ts_schedule_draft WHERE project_id=? AND item_id=? AND user_id=? AND work_date=?",
                projectId, allocation.itemId(), allocation.userId(), allocation.workDate());
        if (allocation.hours().signum() > 0)
            jdbc.update("INSERT INTO ts_schedule_draft(project_id,item_id,user_id,work_date,hours) VALUES(?,?,?,?,?)",
                    projectId, allocation.itemId(), allocation.userId(), allocation.workDate(), allocation.hours());
    }
    public List<Allocation> draft(String projectId) {
        return jdbc.query("SELECT item_id,user_id,work_date,hours FROM ts_schedule_draft WHERE project_id=? ORDER BY work_date,item_id,user_id",
                ALLOCATION, projectId);
    }
    public List<Allocation> currentPublished(String projectId) {
        return jdbc.query("""
            SELECT a.item_id,a.user_id,a.work_date,a.hours FROM ts_schedule_allocation a
            JOIN ts_schedule_plan p ON p.project_id=a.project_id AND p.published_version=a.version_no
            WHERE a.project_id=? ORDER BY a.work_date,a.item_id,a.user_id
            """, ALLOCATION, projectId);
    }
    public List<VisibleAllocation> visibleDraft(String projectId, String viewerId,
            LocalDate from, LocalDate until) {
        return visible("ts_schedule_draft", "", projectId, viewerId, from, until);
    }
    public List<VisibleAllocation> visiblePublished(String projectId, String viewerId,
            LocalDate from, LocalDate until) {
        return visible("ts_schedule_allocation", "JOIN ts_schedule_plan plan ON plan.project_id=a.project_id AND plan.published_version=a.version_no",
                projectId, viewerId, from, until);
    }
    private List<VisibleAllocation> visible(String table, String versionJoin, String projectId,
            String viewerId, LocalDate from, LocalDate until) {
        return jdbc.query("""
            SELECT a.item_id,w.item_key,w.title,w.type,w.status,w.subsystem_id,w.owner_id,
                   a.user_id,a.work_date,a.hours FROM %s a
            %s
            JOIN ts_work_item w ON w.project_id=a.project_id AND w.id=a.item_id
            JOIN ts_project_member viewer ON viewer.project_id=a.project_id AND viewer.user_id=?
            LEFT JOIN ts_subsystem s ON s.project_id=w.project_id AND s.id=w.subsystem_id
            LEFT JOIN ts_subsystem_member grant_row ON grant_row.project_id=w.project_id
                AND grant_row.subsystem_id=w.subsystem_id AND grant_row.user_id=?
            WHERE a.project_id=? AND a.work_date>=? AND a.work_date<?
              AND (w.subsystem_id IS NULL OR s.restricted=FALSE OR grant_row.user_id IS NOT NULL)
            ORDER BY a.work_date,w.priority,w.item_key,a.user_id
            """.formatted(table, versionJoin), VISIBLE, viewerId, viewerId, projectId, from, until);
    }
    public void insertVersion(String projectId, int version, String reason, String conflictReason,
            String actorId, Instant now) {
        jdbc.update("INSERT INTO ts_schedule_version(project_id,version_no,reason,conflict_reason,published_by,published_at) VALUES(?,?,?,?,?,?)",
                projectId, version, reason, conflictReason, actorId, Timestamp.from(now));
    }
    public void insertPublished(String projectId, int version, List<Allocation> allocations) {
        for (Allocation allocation : allocations)
            jdbc.update("INSERT INTO ts_schedule_allocation(project_id,version_no,item_id,user_id,work_date,hours) VALUES(?,?,?,?,?,?)",
                    projectId, version, allocation.itemId(), allocation.userId(), allocation.workDate(), allocation.hours());
    }
    public List<Version> versions(String projectId) {
        return jdbc.query("SELECT * FROM ts_schedule_version WHERE project_id=? ORDER BY version_no DESC LIMIT 20",
                (rs, row) -> new Version(rs.getInt("version_no"), rs.getString("reason"),
                        rs.getString("conflict_reason"), rs.getString("published_by"),
                        instant(rs, "published_at")), projectId);
    }
    public List<Dependency> dependencies(String projectId) {
        return jdbc.query("SELECT predecessor_id,successor_id FROM ts_work_dependency WHERE project_id=?",
                (rs, row) -> new Dependency(rs.getString(1), rs.getString(2)), projectId);
    }
    public BigDecimal crossProjectHours(String userId, LocalDate date, String exceptProjectId) {
        return jdbc.queryForObject("""
            SELECT COALESCE(SUM(a.hours),0) FROM ts_schedule_allocation a
            JOIN ts_schedule_plan p ON p.project_id=a.project_id AND p.published_version=a.version_no
            JOIN ts_project project ON project.id=a.project_id AND project.status<>'ARCHIVED'
            JOIN ts_project_member member ON member.project_id=a.project_id AND member.user_id=a.user_id
            JOIN ts_user user_account ON user_account.id=a.user_id AND user_account.enabled=TRUE
            WHERE a.user_id=? AND a.work_date=? AND a.project_id<>?
            """, BigDecimal.class, userId, date, exceptProjectId);
    }
    public BigDecimal totalPublishedHours(String userId, LocalDate date) {
        return jdbc.queryForObject("""
            SELECT COALESCE(SUM(a.hours),0) FROM ts_schedule_allocation a
            JOIN ts_schedule_plan p ON p.project_id=a.project_id AND p.published_version=a.version_no
            JOIN ts_project project ON project.id=a.project_id AND project.status<>'ARCHIVED'
            JOIN ts_project_member member ON member.project_id=a.project_id AND member.user_id=a.user_id
            JOIN ts_user user_account ON user_account.id=a.user_id AND user_account.enabled=TRUE
            WHERE a.user_id=? AND a.work_date=?
            """, BigDecimal.class, userId, date);
    }
    public void notifyPublished(String id, String projectId, int version, String userId, Instant now) {
        jdbc.update("INSERT INTO ts_schedule_notification(id,project_id,version_no,user_id,created_at) VALUES(?,?,?,?,?)",
                id, projectId, version, userId, Timestamp.from(now));
    }
}
