package com.teamsync.project.persistence;

import org.apache.ibatis.annotations.*;
import java.time.Instant;
import java.util.List;

@Mapper
public interface ProjectMapper {
    @Select("""
        SELECT p.* FROM ts_project p
        JOIN ts_project_member m ON m.project_id = p.id
        WHERE m.user_id = #{userId}
        ORDER BY p.priority ASC, p.created_at DESC, p.id ASC
        LIMIT #{limit} OFFSET #{offset}
        """)
    List<ProjectRow> listVisible(@Param("userId") String userId, @Param("limit") int limit, @Param("offset") int offset);
    @Select("SELECT COUNT(*) FROM ts_project_member WHERE user_id = #{userId}")
    long countVisible(@Param("userId") String userId);
    @Select("""
        SELECT p.* FROM ts_project p
        JOIN ts_project_member m ON m.project_id = p.id
        WHERE p.id = #{projectId} AND m.user_id = #{userId}
        """)
    ProjectRow findVisible(@Param("projectId") String projectId, @Param("userId") String userId);
    @Insert("""
        INSERT INTO ts_project (id, project_key, name, description, priority, status, owner_id, created_at, revision)
        VALUES (#{id}, #{projectKey}, #{name}, #{description}, #{priority}, #{status}, #{ownerId}, #{createdAt}, #{revision})
        """)
    void insert(ProjectRow project);
    @Insert("INSERT INTO ts_project_member (project_id, user_id, joined_at) VALUES (#{projectId}, #{userId}, #{now})")
    void addMember(@Param("projectId") String projectId, @Param("userId") String userId, @Param("now") Instant now);
    @Insert("INSERT INTO ts_project_role (project_id, user_id, role_code) VALUES (#{projectId}, #{userId}, #{role})")
    void addRole(@Param("projectId") String projectId, @Param("userId") String userId, @Param("role") String role);
    @Select("SELECT role_code FROM ts_project_role WHERE project_id = #{projectId} AND user_id = #{userId} ORDER BY role_code")
    List<String> roles(@Param("projectId") String projectId, @Param("userId") String userId);
    @Insert("""
        INSERT INTO ts_audit_event (id, project_id, actor_id, action, target_id, created_at)
        VALUES (#{id}, #{projectId}, #{actorId}, 'PROJECT_CREATED', #{projectId}, #{now})
        """)
    void recordCreated(@Param("id") String id, @Param("projectId") String projectId, @Param("actorId") String actorId, @Param("now") Instant now);
}
