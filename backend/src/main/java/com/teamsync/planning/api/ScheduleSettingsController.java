package com.teamsync.planning.api;

import com.teamsync.planning.application.ScheduleService;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.security.AccountPrincipal;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/v1/planning/settings")
public class ScheduleSettingsController {
    private final ScheduleService schedules;
    public ScheduleSettingsController(ScheduleService schedules) { this.schedules = schedules; }
    @GetMapping
    public ApiResponse<ScheduleService.SettingsView> settings(@AuthenticationPrincipal AccountPrincipal user) {
        return ApiResponse.of(schedules.settings(user.id()));
    }
    @PutMapping
    public ApiResponse<ScheduleService.SettingsView> update(@AuthenticationPrincipal AccountPrincipal user,
            @RequestBody ScheduleService.SettingsChange change) {
        return ApiResponse.of(schedules.updateSettings(user.id(), change));
    }
}
