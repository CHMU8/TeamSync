package com.teamsync.identity.api;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.security.AccountPrincipal;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.web.csrf.CsrfToken;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import jakarta.validation.Valid;
import jakarta.validation.constraints.NotBlank;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/auth")
public class SessionController {
    private final IdentityService identities;
    public SessionController(IdentityService identities) { this.identities = identities; }
    @GetMapping("/csrf")
    public ResponseEntity<ApiResponse<CsrfView>> csrf(CsrfToken token) {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(ApiResponse.of(new CsrfView(token.getHeaderName(), token.getToken())));
    }
    @PostMapping("/register")
    public ResponseEntity<ApiResponse<IdentityService.AccountView>> register(@Valid @RequestBody Registration request) {
        var account = identities.register(request.username(), request.displayName(), request.password());
        return ResponseEntity.status(HttpStatus.CREATED).body(ApiResponse.of(account));
    }
    @GetMapping("/me")
    public ResponseEntity<ApiResponse<IdentityService.AccountView>> me(@AuthenticationPrincipal AccountPrincipal principal) {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(ApiResponse.of(identities.view(principal.id())));
    }
    @PostMapping("/change-password")
    public ResponseEntity<Void> changePassword(@AuthenticationPrincipal AccountPrincipal principal,
            @Valid @RequestBody PasswordChange request) {
        identities.changePassword(principal.id(), request.currentPassword(), request.newPassword());
        return ResponseEntity.noContent().build();
    }
    public record CsrfView(String headerName, String token) {}
    public record Registration(@NotBlank String username, @NotBlank String displayName, @NotBlank String password) {}
    public record PasswordChange(@NotBlank String currentPassword, @NotBlank String newPassword) {}
}
