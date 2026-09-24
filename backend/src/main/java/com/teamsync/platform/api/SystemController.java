package com.teamsync.platform.api;

import com.teamsync.shared.api.ApiResponse;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/system")
public class SystemController {
    @GetMapping("/info")
    public ApiResponse<SystemInfo> info() {
        return ApiResponse.of(new SystemInfo("TeamSync", "合拍团队协作平台", "v1"));
    }
    public record SystemInfo(String name, String displayName, String apiVersion) {}
}
