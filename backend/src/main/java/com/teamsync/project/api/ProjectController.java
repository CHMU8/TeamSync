package com.teamsync.project.api;

import com.teamsync.project.application.ProjectService;
import com.teamsync.project.application.ProjectView;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.api.PageResult;
import com.teamsync.shared.security.AccountPrincipal;
import jakarta.validation.Valid;
import jakarta.validation.constraints.*;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;
import java.net.URI;

@RestController
@RequestMapping("/api/v1/projects")
public class ProjectController {
    private final ProjectService projects;
    public ProjectController(ProjectService projects) { this.projects = projects; }
    @GetMapping
    public ApiResponse<PageResult<ProjectView>> list(@AuthenticationPrincipal AccountPrincipal user,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(projects.list(user.id(), page, size));
    }
    @GetMapping("/{projectId}")
    public ApiResponse<ProjectService.ProjectDetail> detail(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String projectId) {
        return ApiResponse.of(projects.detail(user.id(), projectId));
    }
    @PostMapping
    public ResponseEntity<ApiResponse<ProjectService.ProjectDetail>> create(@AuthenticationPrincipal AccountPrincipal user, @Valid @RequestBody CreateProject request) {
        var result = projects.create(user.id(), request.key(), request.name(), request.description(), request.priority());
        return ResponseEntity.created(URI.create("/api/v1/projects/" + result.project().id())).body(ApiResponse.of(result));
    }
    public record CreateProject(
            @NotBlank @Pattern(regexp = "[A-Za-z][A-Za-z0-9]{0,11}", message = "代号应以字母开头，最多 12 位字母或数字") String key,
            @NotBlank @Size(max = 100) String name,
            @Size(max = 2000) String description,
            @NotNull @Min(0) @Max(3) Integer priority) {}
}
