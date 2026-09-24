package com.teamsync.identity.persistence;

import com.baomidou.mybatisplus.core.mapper.BaseMapper;
import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

@Mapper
public interface UserAccountMapper extends BaseMapper<UserAccount> {
    @Select("SELECT * FROM ts_user WHERE username = #{username}")
    UserAccount findByUsername(@Param("username") String username);
    @Select("SELECT id FROM ts_bootstrap_lock WHERE id = 1 FOR UPDATE")
    Integer lockBootstrap();
    @Select("SELECT COUNT(*) FROM ts_user")
    long countAccounts();
}
