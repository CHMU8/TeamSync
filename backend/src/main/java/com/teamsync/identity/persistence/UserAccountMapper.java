package com.teamsync.identity.persistence;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;
import org.apache.ibatis.annotations.Insert;
import org.apache.ibatis.annotations.Update;
import java.time.Instant;
import java.util.List;

@Mapper
public interface UserAccountMapper extends BaseMapper<UserAccount> {
    @Select("SELECT * FROM ts_user WHERE username = #{username}")
    UserAccount findByUsername(@Param("username") String username);
    @Select("SELECT id FROM ts_bootstrap_lock WHERE id = 1 FOR UPDATE")
    Integer lockBootstrap();
    @Select("SELECT COUNT(*) FROM ts_user")
    long countAccounts();
    @Select("SELECT * FROM ts_user WHERE id = #{id} FOR UPDATE")
    UserAccount lockById(@Param("id") String id);
    @Select("SELECT COUNT(*) FROM ts_user WHERE platform_admin = TRUE AND enabled = TRUE")
    long countEnabledAdmins();
    @Select("""
        SELECT COUNT(*) FROM ts_project_role r
        WHERE r.user_id=#{userId} AND r.role_code='MANAGER'
          AND NOT EXISTS (
            SELECT 1 FROM ts_project_role other JOIN ts_user u ON u.id=other.user_id
            WHERE other.project_id=r.project_id AND other.role_code='MANAGER'
              AND other.user_id<>#{userId} AND u.enabled=TRUE
          )
        """)
    long countSoleManagedProjects(@Param("userId") String userId);
    @Select("SELECT COUNT(*) FROM ts_project WHERE owner_id=#{userId}")
    long countOwnedProjects(@Param("userId") String userId);
    @Update("UPDATE ts_todo SET status='CANCELLED' WHERE user_id=#{userId} AND status='OPEN'")
    int cancelUserTodos(@Param("userId") String userId);
    @Select("""
        SELECT COUNT(*) FROM ts_work_item w JOIN ts_project p ON p.id=w.project_id
        WHERE p.status<>'ARCHIVED' AND (w.owner_id=#{userId} OR w.reviewer_id=#{userId})
          AND w.status NOT IN ('DONE','CLOSED','CANCELLED','WONT_FIX')
        """)
    long countActiveWorkAssignments(@Param("userId") String userId);
    @Select("SELECT * FROM ts_user ORDER BY created_at DESC, id ASC LIMIT #{limit} OFFSET #{offset}")
    List<UserAccount> list(@Param("limit") int limit, @Param("offset") int offset);
    @Select("""
        SELECT * FROM ts_user WHERE enabled = TRUE AND
        (LOWER(username) LIKE CONCAT('%', #{query}, '%') OR LOWER(display_name) LIKE CONCAT('%', #{query}, '%'))
        ORDER BY username ASC LIMIT 20
        """)
    List<UserAccount> searchEnabled(@Param("query") String query);
    @Insert("INSERT INTO ts_account_audit (id, actor_id, target_id, action, created_at) VALUES (#{id}, #{actorId}, #{targetId}, #{action}, #{now})")
    void audit(@Param("id") String id, @Param("actorId") String actorId, @Param("targetId") String targetId,
            @Param("action") String action, @Param("now") Instant now);
}
