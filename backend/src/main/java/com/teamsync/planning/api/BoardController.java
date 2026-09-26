package com.teamsync.planning.api;

import com.teamsync.planning.application.BoardService;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.api.PageResult;
import com.teamsync.shared.security.AccountPrincipal;
import jakarta.validation.constraints.Max;
import jakarta.validation.constraints.Min;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api/v1/boards")
public class BoardController {
    private final BoardService boards;
    public BoardController(BoardService boards) { this.boards = boards; }
    @GetMapping("/projects")
    public ApiResponse<PageResult<BoardService.PortfolioCard>> portfolio(@AuthenticationPrincipal AccountPrincipal user,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(boards.portfolio(user.id(), page, size));
    }
    @GetMapping("/projects/{projectId}/work-items")
    public ApiResponse<BoardService.TaskBoard> project(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestParam(required = false) String type,
            @RequestParam(required = false) String subsystemId,
            @RequestParam(required = false) String ownerId,
            @RequestParam(required = false) String targetVersion) {
        return ApiResponse.of(boards.taskBoard(user.id(), projectId, type, subsystemId, ownerId, targetVersion));
    }
}
