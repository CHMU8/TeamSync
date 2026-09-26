package com.teamsync.collaboration.api;

import com.teamsync.collaboration.application.InboxService;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.api.PageResult;
import com.teamsync.shared.security.AccountPrincipal;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/v1/inbox")
public class InboxController {
    private final InboxService inbox;
    public InboxController(InboxService inbox) { this.inbox = inbox; }
    @GetMapping("/counts")
    public ApiResponse<InboxService.Counts> counts(@AuthenticationPrincipal AccountPrincipal user) {
        return ApiResponse.of(inbox.counts(user.id()));
    }
    @GetMapping("/notifications")
    public ApiResponse<PageResult<InboxService.NotificationView>> notifications(@AuthenticationPrincipal AccountPrincipal user,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(inbox.notifications(user.id(), page, size));
    }
    @PostMapping("/notifications/{id}/read")
    public ResponseEntity<Void> read(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String id) {
        inbox.markRead(user.id(), id);
        return ResponseEntity.noContent().build();
    }
    @GetMapping("/work-notifications")
    public ApiResponse<PageResult<InboxService.WorkNotificationView>> workNotifications(@AuthenticationPrincipal AccountPrincipal user,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(inbox.workNotifications(user.id(), page, size));
    }
    @PostMapping("/work-notifications/{id}/read")
    public ResponseEntity<Void> readWork(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String id) {
        inbox.markWorkRead(user.id(), id);
        return ResponseEntity.noContent().build();
    }
    @GetMapping("/schedule-notifications")
    public ApiResponse<PageResult<InboxService.ScheduleNotificationView>> scheduleNotifications(
            @AuthenticationPrincipal AccountPrincipal user,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(inbox.scheduleNotifications(user.id(), page, size));
    }
    @PostMapping("/schedule-notifications/{id}/read")
    public ResponseEntity<Void> readSchedule(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String id) {
        inbox.markScheduleRead(user.id(), id);
        return ResponseEntity.noContent().build();
    }
    @GetMapping("/todos")
    public ApiResponse<PageResult<InboxService.TodoView>> todos(@AuthenticationPrincipal AccountPrincipal user,
            @RequestParam(required = false) String status,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(inbox.todos(user.id(), status, page, size));
    }
    @PostMapping("/todos/{id}/complete")
    public ResponseEntity<Void> complete(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String id) {
        inbox.completeTodo(user.id(), id);
        return ResponseEntity.noContent().build();
    }
}
