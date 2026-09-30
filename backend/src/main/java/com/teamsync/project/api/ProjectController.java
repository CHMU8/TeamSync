package com.teamsync.project.api;

import com.teamsync.project.application.ProjectService;
import com.teamsync.project.application.ProjectView;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.api.PageResult;
import com.teamsync.shared.security.AccountPrincipal;
import jakarta.validation.Valid;
import jakarta.validation.constraints.*;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;
import java.net.URI;
import java.util.List;
import java.time.LocalDate;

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
    @GetMapping("/tree")
    public ApiResponse<List<ProjectService.ProjectTreeEntry>> tree(@AuthenticationPrincipal AccountPrincipal user) {
        return ApiResponse.of(projects.tree(user.id()));
    }
    @GetMapping("/{projectId}")
    public ApiResponse<ProjectService.ProjectDetail> detail(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String projectId) {
        return ApiResponse.of(projects.detail(user.id(), projectId));
    }
    @PostMapping
    public ResponseEntity<ApiResponse<ProjectService.ProjectDetail>> create(@AuthenticationPrincipal AccountPrincipal user, @Valid @RequestBody CreateProject request) {
        var result = projects.create(user.id(), request.parentId(), request.name(), request.description(), request.priority());
        return ResponseEntity.created(URI.create("/api/v1/projects/" + result.project().id())).body(ApiResponse.of(result));
    }
    @PutMapping("/{projectId}")
    public ApiResponse<ProjectService.ProjectDetail> update(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @Valid @RequestBody UpdateProject request) {
        return ApiResponse.of(projects.update(user.id(), projectId, request.name(), request.description(),
                request.priority(), request.status(), request.ownerId(), request.targetDate(), request.revision()));
    }
    @PostMapping("/{projectId}/archive")
    public ApiResponse<ProjectService.ProjectDetail> archive(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @Valid @RequestBody RevisionChange request) {
        return ApiResponse.of(projects.archive(user.id(), projectId, request.revision()));
    }
    @PostMapping("/{projectId}/restore")
    public ApiResponse<ProjectService.ProjectDetail> restore(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @Valid @RequestBody RevisionChange request) {
        return ApiResponse.of(projects.restore(user.id(), projectId, request.revision()));
    }
    @GetMapping("/{projectId}/members")
    public ApiResponse<List<ProjectService.ProjectMember>> members(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId) {
        return ApiResponse.of(projects.members(user.id(), projectId));
    }
    @GetMapping("/{projectId}/candidate-users")
    public ApiResponse<List<IdentityService.AccountOption>> candidates(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestParam(defaultValue = "") String query) {
        return ApiResponse.of(projects.candidates(user.id(), projectId, query));
    }
    @PostMapping("/{projectId}/members")
    public ResponseEntity<ApiResponse<ProjectService.ProjectMember>> addMember(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @Valid @RequestBody AddMember request) {
        return ResponseEntity.status(201).body(ApiResponse.of(projects.addMember(user.id(), projectId,
                request.userId(), request.roles())));
    }
    @PutMapping("/{projectId}/members/{memberId}/roles")
    public ApiResponse<ProjectService.ProjectMember> roles(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String memberId, @Valid @RequestBody RoleChange request) {
        return ApiResponse.of(projects.setMemberRoles(user.id(), projectId, memberId, request.roles()));
    }
    @DeleteMapping("/{projectId}/members/{memberId}")
    public ResponseEntity<Void> removeMember(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String memberId) {
        projects.removeMember(user.id(), projectId, memberId);
        return ResponseEntity.noContent().build();
    }
    @GetMapping("/{projectId}/subsystems")
    public ApiResponse<List<ProjectService.SubsystemView>> subsystems(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId) {
        return ApiResponse.of(projects.visibleSubsystems(user.id(), projectId));
    }
    @GetMapping("/{projectId}/subsystems/manage")
    public ApiResponse<List<ProjectService.SubsystemSettings>> managedSubsystems(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId) {
        return ApiResponse.of(projects.managedSubsystems(user.id(), projectId));
    }
    @GetMapping("/{projectId}/subsystems/{subsystemId}")
    public ApiResponse<ProjectService.SubsystemView> subsystem(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String subsystemId) {
        return ApiResponse.of(projects.visibleSubsystem(user.id(), projectId, subsystemId));
    }
    @PostMapping("/{projectId}/subsystems")
    public ResponseEntity<ApiResponse<ProjectService.SubsystemSettings>> createSubsystem(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @Valid @RequestBody SubsystemChange request) {
        return ResponseEntity.status(201).body(ApiResponse.of(projects.createSubsystem(user.id(), projectId,
                request.name(), request.description(), request.ownerId(), request.restricted(), request.memberIds())));
    }
    @PutMapping("/{projectId}/subsystems/{subsystemId}")
    public ApiResponse<ProjectService.SubsystemSettings> updateSubsystem(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String subsystemId, @Valid @RequestBody SubsystemChange request) {
        return ApiResponse.of(projects.updateSubsystem(user.id(), projectId, subsystemId,
                request.name(), request.description(), request.ownerId(), request.restricted(), request.memberIds()));
    }
    public record CreateProject(
            String parentId,
            @NotBlank @Size(max = 100) String name,
            @Size(max = 2000) String description,
            @Min(0) @Max(3) Integer priority) {}
    public record UpdateProject(@NotBlank @Size(max = 100) String name, @Size(max = 2000) String description,
            @NotNull @Min(0) @Max(3) Integer priority, @NotBlank String status, @NotBlank String ownerId,
            LocalDate targetDate, @NotNull @Min(0) Long revision) {}
    public record RevisionChange(@NotNull @Min(0) Long revision) {}
    public record AddMember(@NotBlank String userId, @NotEmpty List<String> roles) {}
    public record RoleChange(@NotEmpty List<String> roles) {}
    public record SubsystemChange(@NotBlank @Size(max = 100) String name, @Size(max = 2000) String description,
            String ownerId, @NotNull Boolean restricted, List<String> memberIds) {}
}
