package com.teamsync.workitem.api;

import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.api.PageResult;
import com.teamsync.shared.security.AccountPrincipal;
import com.teamsync.workitem.application.WorkService;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/v1/work-items")
public class MyWorkController {
    private final WorkService work;
    public MyWorkController(WorkService work) { this.work = work; }
    @GetMapping("/mine")
    public ApiResponse<PageResult<WorkService.WorkSummary>> mine(@AuthenticationPrincipal AccountPrincipal user,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(work.mine(user.id(), page, size));
    }
}
