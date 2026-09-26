package com.teamsync.planning.api;

import com.teamsync.planning.application.ScheduleService;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.security.AccountPrincipal;
import org.springframework.format.annotation.DateTimeFormat;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;
import java.time.LocalDate;
import java.util.List;

@RestController
@RequestMapping("/api/v1/projects/{projectId}/schedule")
public class ScheduleController {
    private final ScheduleService schedules;
    public ScheduleController(ScheduleService schedules) { this.schedules = schedules; }
    @GetMapping
    public ApiResponse<ScheduleService.WeekView> week(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId,
            @RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate weekStart) {
        return ApiResponse.of(schedules.week(user.id(), projectId, weekStart));
    }
    @PutMapping("/draft")
    public ApiResponse<ScheduleService.WeekView> draft(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestBody ScheduleService.DraftChange change) {
        return ApiResponse.of(schedules.editDraft(user.id(), projectId, change));
    }
    @PostMapping("/publish")
    public ApiResponse<ScheduleService.PublishResult> publish(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestBody ScheduleService.PublishChange change) {
        return ApiResponse.of(schedules.publish(user.id(), projectId, change));
    }
    @GetMapping("/capacity")
    public ApiResponse<List<ScheduleService.CapacityView>> capacity(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId,
            @RequestParam @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate weekStart) {
        return ApiResponse.of(schedules.capacity(user.id(), projectId, weekStart));
    }
    @PutMapping("/capacity/{memberId}/{date}")
    public ApiResponse<ScheduleService.CapacityView> capacityDay(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String memberId,
            @PathVariable @DateTimeFormat(iso = DateTimeFormat.ISO.DATE) LocalDate date,
            @RequestBody ScheduleService.CapacityChange change) {
        return ApiResponse.of(schedules.updateCapacity(user.id(), projectId, memberId, date, change));
    }
}
