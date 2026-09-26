package com.teamsync.identity.api;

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

@RestController
@RequestMapping("/api/v1/users")
public class AccountController {
    private final IdentityService identities;
    public AccountController(IdentityService identities) { this.identities = identities; }

    @GetMapping
    public ApiResponse<PageResult<IdentityService.ManagedAccount>> list(@AuthenticationPrincipal AccountPrincipal actor,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(identities.list(actor.id(), page, size));
    }
    @PostMapping
    public ResponseEntity<ApiResponse<IdentityService.ManagedAccount>> create(@AuthenticationPrincipal AccountPrincipal actor,
            @Valid @RequestBody CreateAccount request) {
        var result = identities.create(actor.id(), request.username(), request.displayName(), request.password());
        return ResponseEntity.created(URI.create("/api/v1/users/" + result.id())).body(ApiResponse.of(result));
    }
    @PutMapping("/{id}/name")
    public ApiResponse<IdentityService.ManagedAccount> rename(@AuthenticationPrincipal AccountPrincipal actor,
            @PathVariable String id, @Valid @RequestBody NameChange request) {
        return ApiResponse.of(identities.rename(actor.id(), id, request.displayName()));
    }
    @PutMapping("/{id}/enabled")
    public ApiResponse<IdentityService.ManagedAccount> enabled(@AuthenticationPrincipal AccountPrincipal actor,
            @PathVariable String id, @Valid @RequestBody EnabledChange request) {
        return ApiResponse.of(identities.setEnabled(actor.id(), id, request.enabled()));
    }
    @PutMapping("/{id}/platform-admin")
    public ApiResponse<IdentityService.ManagedAccount> platformAdmin(@AuthenticationPrincipal AccountPrincipal actor,
            @PathVariable String id, @Valid @RequestBody AdminChange request) {
        return ApiResponse.of(identities.setPlatformAdmin(actor.id(), id, request.platformAdmin()));
    }
    @PostMapping("/{id}/reset-password")
    public ResponseEntity<Void> resetPassword(@AuthenticationPrincipal AccountPrincipal actor,
            @PathVariable String id, @Valid @RequestBody PasswordReset request) {
        identities.resetPassword(actor.id(), id, request.password());
        return ResponseEntity.noContent().build();
    }
    public record CreateAccount(@NotBlank String username, @NotBlank String displayName, @NotBlank String password) {}
    public record NameChange(@NotBlank String displayName) {}
    public record EnabledChange(@NotNull Boolean enabled) {}
    public record AdminChange(@NotNull Boolean platformAdmin) {}
    public record PasswordReset(@NotBlank String password) {}
}
