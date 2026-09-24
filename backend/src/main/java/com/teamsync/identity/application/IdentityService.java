package com.teamsync.identity.application;

import com.teamsync.identity.persistence.UserAccount;
import com.teamsync.identity.persistence.UserAccountMapper;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.security.AccountPrincipal;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.userdetails.UserDetails;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.core.userdetails.UsernameNotFoundException;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.time.Instant;
import java.util.Locale;
import java.util.UUID;

@Service
public class IdentityService implements UserDetailsService {
    private final UserAccountMapper accounts;
    private final PasswordEncoder passwords;
    public IdentityService(UserAccountMapper accounts, PasswordEncoder passwords) {
        this.accounts = accounts; this.passwords = passwords;
    }
    @Override
    public UserDetails loadUserByUsername(String username) throws UsernameNotFoundException {
        UserAccount account = accounts.findByUsername(normalizeUsername(username));
        if (account == null) throw new UsernameNotFoundException("Invalid credentials");
        return new AccountPrincipal(account.getId(), account.getUsername(), account.getPasswordHash(), account.isEnabled());
    }
    public boolean isActive(String id) {
        UserAccount account = accounts.selectById(id);
        return account != null && account.isEnabled();
    }
    public AccountView view(String id) {
        UserAccount account = accounts.selectById(id);
        if (account == null || !account.isEnabled()) throw new BusinessException(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED", "请重新登录");
        return new AccountView(account.getId(), account.getUsername(), account.getDisplayName(), account.isPlatformAdmin());
    }
    public void requirePlatformAdmin(String id) {
        if (!view(id).platformAdmin()) throw new BusinessException(HttpStatus.FORBIDDEN, "PLATFORM_ADMIN_REQUIRED", "只有平台管理员可以创建项目");
    }
    @Transactional
    public void bootstrap(String username, String password, String displayName) {
        String normalized = normalizeUsername(username);
        if (!normalized.matches("[a-z0-9][a-z0-9._-]{2,63}") || password == null || password.length() < 12 || password.getBytes(java.nio.charset.StandardCharsets.UTF_8).length > 72 || displayName == null || displayName.isBlank() || displayName.length() > 100) {
            throw new IllegalArgumentException("Bootstrap requires a valid username, display name, and a password of 12-72 characters");
        }
        if (accounts.lockBootstrap() == null) throw new IllegalStateException("Database migrations have not initialized the bootstrap lock");
        if (accounts.countAccounts() != 0) return;
        UserAccount account = new UserAccount();
        account.setId(UUID.randomUUID().toString()); account.setUsername(normalized);
        account.setDisplayName(displayName.trim()); account.setPasswordHash(passwords.encode(password));
        account.setEnabled(true); account.setPlatformAdmin(true); account.setCreatedAt(Instant.now());
        accounts.insert(account);
    }
    public static String normalizeUsername(String username) {
        return username == null ? "" : username.trim().toLowerCase(Locale.ROOT);
    }
    public record AccountView(String id, String username, String displayName, boolean platformAdmin) {}
}
