package com.teamsync.project.persistence;

import org.apache.ibatis.annotations.*;
import java.time.Instant;
import java.util.List;

@Mapper
public interface ProjectMapper {
    @Select("""
        SELECT p.id,p.parent_id,p.project_key,p.name,p.description,p.priority,p.status,p.owner_id,
               p.target_date,p.created_at,p.revision FROM ts_project p
        JOIN ts_project_member m ON m.project_id = p.id
        WHERE m.user_id = #{userId}
        ORDER BY p.priority ASC, p.created_at DESC, p.id ASC
        LIMIT #{limit} OFFSET #{offset}
        """)
    List<ProjectRow> listVisible(@Param("userId") String userId, @Param("limit") int limit, @Param("offset") int offset);
    @Select("""
        SELECT p.id,p.parent_id,p.project_key,p.name,p.description,p.priority,p.status,p.owner_id,
               p.target_date,p.created_at,p.revision FROM ts_project p
        JOIN ts_project_member m ON m.project_id=p.id
        WHERE m.user_id=#{userId}
        ORDER BY p.created_at ASC, p.id ASC
        """)
    List<ProjectRow> treeVisible(@Param("userId") String userId);
    @Select("""
        SELECT r.project_id FROM ts_project_role r
        JOIN ts_project p ON p.id=r.project_id
        WHERE r.user_id=#{userId} AND r.role_code='MANAGER' AND p.status<>'ARCHIVED'
        """)
    List<String> creatableParentIds(@Param("userId") String userId);
    @Select("SELECT COUNT(*) FROM ts_project_member WHERE user_id = #{userId}")
    long countVisible(@Param("userId") String userId);
    @Select("""
        SELECT p.id,p.parent_id,p.project_key,p.name,p.description,p.priority,p.status,p.owner_id,
               p.target_date,p.created_at,p.revision FROM ts_project p
        JOIN ts_project_member m ON m.project_id = p.id
        WHERE p.id = #{projectId} AND m.user_id = #{userId}
        """)
    ProjectRow findVisible(@Param("projectId") String projectId, @Param("userId") String userId);
    @Select("""
        SELECT id,parent_id,project_key,name,description,priority,status,owner_id,target_date,created_at,revision
        FROM ts_project WHERE id = #{projectId} FOR UPDATE
        """)
    ProjectRow lockProject(@Param("projectId") String projectId);
    @Update("""
        UPDATE ts_project SET name=#{name}, description=#{description}, priority=#{priority},
          status=#{status}, owner_id=#{ownerId}, target_date=#{targetDate},
          revision=revision+1 WHERE id=#{projectId} AND revision=#{revision}
        """)
    int updateProject(@Param("projectId") String projectId, @Param("name") String name,
            @Param("description") String description, @Param("priority") int priority,
            @Param("status") String status, @Param("ownerId") String ownerId,
            @Param("targetDate") java.time.LocalDate targetDate, @Param("revision") long revision);
    @Update("""
        UPDATE ts_project SET status_before_archive=status, status='ARCHIVED', revision=revision+1
        WHERE id=#{projectId} AND revision=#{revision} AND status<>'ARCHIVED'
        """)
    int archiveProject(@Param("projectId") String projectId, @Param("revision") long revision);
    @Update("UPDATE ts_todo SET status='CANCELLED' WHERE project_id=#{projectId} AND status='OPEN'")
    int cancelProjectTodos(@Param("projectId") String projectId);
    @Update("""
        UPDATE ts_project SET status=COALESCE(status_before_archive, 'PLANNING'),
          status_before_archive=NULL, revision=revision+1
        WHERE id=#{projectId} AND revision=#{revision} AND status='ARCHIVED'
        """)
    int restoreProject(@Param("projectId") String projectId, @Param("revision") long revision);
    @Insert("""
        INSERT INTO ts_project (id, parent_id, project_key, name, description, priority, status, owner_id, target_date, created_at, revision)
        VALUES (#{id}, #{parentId}, #{projectKey}, #{name}, #{description}, #{priority}, #{status}, #{ownerId}, #{targetDate}, #{createdAt}, #{revision})
        """)
    void insert(ProjectRow project);
    @Select("SELECT COUNT(*) FROM ts_project WHERE project_key=#{projectKey}")
    long countKey(@Param("projectKey") String projectKey);
    @Select("SELECT COUNT(*) FROM ts_project WHERE parent_id=#{projectId} AND status<>'ARCHIVED'")
    long countActiveChildren(@Param("projectId") String projectId);
    @Insert("INSERT INTO ts_project_member (project_id, user_id, joined_at) VALUES (#{projectId}, #{userId}, #{now})")
    void addMember(@Param("projectId") String projectId, @Param("userId") String userId, @Param("now") Instant now);
    @Insert("INSERT INTO ts_project_role (project_id, user_id, role_code) VALUES (#{projectId}, #{userId}, #{role})")
    void addRole(@Param("projectId") String projectId, @Param("userId") String userId, @Param("role") String role);
    @Select("SELECT role_code FROM ts_project_role WHERE project_id = #{projectId} AND user_id = #{userId} ORDER BY role_code")
    List<String> roles(@Param("projectId") String projectId, @Param("userId") String userId);
    @Select("""
        SELECT u.id, u.username, u.display_name, u.enabled, m.joined_at
        FROM ts_project_member m JOIN ts_user u ON u.id=m.user_id
        WHERE m.project_id=#{projectId} ORDER BY m.joined_at ASC, u.username ASC
        """)
    List<ProjectMemberRow> members(@Param("projectId") String projectId);
    @Select("SELECT COUNT(*) FROM ts_project_member WHERE project_id=#{projectId} AND user_id=#{userId}")
    long countMember(@Param("projectId") String projectId, @Param("userId") String userId);
    @Select("""
        SELECT COUNT(*) FROM ts_project_role r JOIN ts_user u ON u.id=r.user_id
        WHERE r.project_id=#{projectId} AND r.role_code='MANAGER' AND u.enabled=TRUE
        """)
    long countEnabledManagers(@Param("projectId") String projectId);
    @Delete("DELETE FROM ts_project_role WHERE project_id=#{projectId} AND user_id=#{userId}")
    int removeRoles(@Param("projectId") String projectId, @Param("userId") String userId);
    @Delete("DELETE FROM ts_subsystem_member WHERE project_id=#{projectId} AND user_id=#{userId}")
    int removeSubsystemGrantsForMember(@Param("projectId") String projectId, @Param("userId") String userId);
    @Update("UPDATE ts_subsystem SET owner_id=NULL WHERE project_id=#{projectId} AND owner_id=#{userId}")
    int clearSubsystemOwner(@Param("projectId") String projectId, @Param("userId") String userId);
    @Delete("DELETE FROM ts_project_member WHERE project_id=#{projectId} AND user_id=#{userId}")
    int removeMember(@Param("projectId") String projectId, @Param("userId") String userId);
    @Update("UPDATE ts_todo SET status='CANCELLED' WHERE project_id=#{projectId} AND user_id=#{userId} AND status='OPEN'")
    int cancelMemberTodos(@Param("projectId") String projectId, @Param("userId") String userId);
    @Update("""
        UPDATE ts_todo SET status='CANCELLED' WHERE project_id=#{projectId} AND user_id=#{userId} AND status='OPEN'
          AND document_id IN (SELECT id FROM ts_document WHERE project_id=#{projectId} AND subsystem_id=#{subsystemId})
        """)
    int cancelSubsystemTodos(@Param("projectId") String projectId, @Param("subsystemId") String subsystemId,
            @Param("userId") String userId);
    @Select("""
        SELECT COUNT(*) FROM ts_work_item WHERE project_id=#{projectId}
          AND (owner_id=#{userId} OR reviewer_id=#{userId})
          AND status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')
        """)
    long countActiveWorkAssignments(@Param("projectId") String projectId, @Param("userId") String userId);
    @Select("""
        SELECT COUNT(*) FROM ts_work_item WHERE project_id=#{projectId} AND subsystem_id=#{subsystemId}
          AND (owner_id=#{userId} OR reviewer_id=#{userId})
          AND status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')
        """)
    long countActiveSubsystemAssignments(@Param("projectId") String projectId,
            @Param("subsystemId") String subsystemId, @Param("userId") String userId);
    @Select("""
        SELECT s.id,s.project_id,s.name,s.description,s.owner_id,s.restricted FROM ts_subsystem s JOIN ts_project_member m ON m.project_id=s.project_id
        LEFT JOIN ts_subsystem_member g ON g.project_id=s.project_id AND g.subsystem_id=s.id AND g.user_id=m.user_id
        WHERE s.project_id=#{projectId} AND m.user_id=#{userId} AND (s.restricted=FALSE OR g.user_id IS NOT NULL)
        ORDER BY s.name ASC
        """)
    List<SubsystemRow> visibleSubsystems(@Param("projectId") String projectId, @Param("userId") String userId);
    @Select("""
        SELECT s.id,s.project_id,s.name,s.description,s.owner_id,s.restricted FROM ts_subsystem s JOIN ts_project_member m ON m.project_id=s.project_id
        LEFT JOIN ts_subsystem_member g ON g.project_id=s.project_id AND g.subsystem_id=s.id AND g.user_id=m.user_id
        WHERE s.project_id=#{projectId} AND s.id=#{subsystemId} AND m.user_id=#{userId}
          AND (s.restricted=FALSE OR g.user_id IS NOT NULL)
        """)
    SubsystemRow visibleSubsystem(@Param("projectId") String projectId, @Param("subsystemId") String subsystemId,
            @Param("userId") String userId);
    @Select("SELECT id,project_id,name,description,owner_id,restricted FROM ts_subsystem WHERE project_id=#{projectId} ORDER BY name ASC")
    List<SubsystemRow> allSubsystems(@Param("projectId") String projectId);
    @Select("SELECT id,project_id,name,description,owner_id,restricted FROM ts_subsystem WHERE project_id=#{projectId} AND id=#{subsystemId}")
    SubsystemRow findSubsystem(@Param("projectId") String projectId, @Param("subsystemId") String subsystemId);
    @Insert("""
        INSERT INTO ts_subsystem(id,project_id,name,description,owner_id,restricted)
        VALUES(#{id},#{projectId},#{name},#{description},#{ownerId},#{restricted})
        """)
    int insertSubsystem(SubsystemRow subsystem);
    @Update("""
        UPDATE ts_subsystem SET name=#{name}, description=#{description}, owner_id=#{ownerId}, restricted=#{restricted}
        WHERE project_id=#{projectId} AND id=#{id}
        """)
    int updateSubsystem(SubsystemRow subsystem);
    @Select("SELECT user_id FROM ts_subsystem_member WHERE project_id=#{projectId} AND subsystem_id=#{subsystemId} ORDER BY user_id")
    List<String> subsystemGrants(@Param("projectId") String projectId, @Param("subsystemId") String subsystemId);
    @Delete("DELETE FROM ts_subsystem_member WHERE project_id=#{projectId} AND subsystem_id=#{subsystemId}")
    int clearSubsystemGrants(@Param("projectId") String projectId, @Param("subsystemId") String subsystemId);
    @Insert("INSERT INTO ts_subsystem_member(project_id,subsystem_id,user_id) VALUES(#{projectId},#{subsystemId},#{userId})")
    int addSubsystemGrant(@Param("projectId") String projectId, @Param("subsystemId") String subsystemId,
            @Param("userId") String userId);
    @Insert("""
        INSERT INTO ts_audit_event (id, project_id, actor_id, action, target_id, created_at)
        VALUES (#{id}, #{projectId}, #{actorId}, 'PROJECT_CREATED', #{projectId}, #{now})
        """)
    void recordCreated(@Param("id") String id, @Param("projectId") String projectId, @Param("actorId") String actorId, @Param("now") Instant now);
    @Insert("""
        INSERT INTO ts_audit_event(id,project_id,actor_id,action,target_id,created_at)
        VALUES(#{id},#{projectId},#{actorId},#{action},#{targetId},#{now})
        """)
    int audit(@Param("id") String id, @Param("projectId") String projectId, @Param("actorId") String actorId,
            @Param("action") String action, @Param("targetId") String targetId, @Param("now") Instant now);
}
