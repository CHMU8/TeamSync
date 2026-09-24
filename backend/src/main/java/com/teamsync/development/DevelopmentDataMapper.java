package com.teamsync.development;

import org.apache.ibatis.annotations.Mapper;
import org.apache.ibatis.annotations.Param;
import org.apache.ibatis.annotations.Select;

@Mapper
public interface DevelopmentDataMapper {
    @Select("SELECT COUNT(*) FROM ts_project WHERE id = #{id}")
    long countProject(@Param("id") String id);
}
