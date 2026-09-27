package com.teamsync.identity.application;

import com.teamsync.identity.persistence.UserAccount;
import com.teamsync.identity.persistence.UserAccountMapper;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.security.AccountPrincipal;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.http.HttpStatus;
import org.springframework.security.core.userdetails.UserDetails;
import org.springframework.security.core.userdetails.UserDetailsService;
import org.springframework.security.core.userdetails.UsernameNotFoundException;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.List;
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
        return new AccountPrincipal(account.getId(), account.getUsername(), account.getPasswordHash(),
                account.isEnabled(), account.getCredentialRevision());
    }
    public boolean isCurrentPrincipal(AccountPrincipal principal) {
        UserAccount account = accounts.selectById(principal.id());
        return account != null && account.isEnabled() && account.getCredentialRevision() == principal.credentialRevision();
    }
    public AccountView view(String id) {
        UserAccount account = accounts.selectById(id);
        if (account == null || !account.isEnabled()) throw new BusinessException(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED", "请重新登录");
        return new AccountView(account.getId(), account.getUsername(), account.getDisplayName(), account.isPlatformAdmin());
    }
    public void requirePlatformAdmin(String id) {
        if (!view(id).platformAdmin()) throw new BusinessException(HttpStatus.FORBIDDEN, "PLATFORM_ADMIN_REQUIRED", "需要平台管理员权限");
    }
    public void serializePermissionChange() {
        if (accounts.lockBootstrap() == null) throw new IllegalStateException("数据库尚未初始化");
    }
    public void requirePlatformAdminForWrite(String id) {
        serializePermissionChange();
        requirePlatformAdmin(id);
    }
    @Transactional(readOnly = true)
    public com.teamsync.shared.api.PageResult<ManagedAccount> list(String actorId, int page, int size) {
        requirePlatformAdmin(actorId);
        return new com.teamsync.shared.api.PageResult<>(
                accounts.list(size, (page - 1) * size).stream().map(ManagedAccount::from).toList(),
                accounts.countAccounts(), page, size);
    }
    @Transactional(readOnly = true)
    public List<AccountOption> searchEnabled(String query) {
        String normalized = query == null ? "" : query.trim().toLowerCase(Locale.ROOT);
        if (normalized.length() < 2 || normalized.length() > 100 || normalized.indexOf('%') >= 0
                || normalized.indexOf('_') >= 0 || normalized.indexOf('\\') >= 0) return List.of();
        return accounts.searchEnabled(normalized).stream()
                .map(a -> new AccountOption(a.getId(), a.getUsername(), a.getDisplayName())).toList();
    }
    @Transactional
    public ManagedAccount create(String actorId, String username, String displayName, String password) {
        requirePlatformAdminForWrite(actorId);
        UserAccount account = newAccount(username, displayName, password);
        insertNew(account);
        audit(actorId, account.getId(), "ACCOUNT_CREATED");
        return ManagedAccount.from(account);
    }
    @Transactional
    public AccountView register(String username, String displayName, String password) {
        serializePermissionChange();
        if (accounts.countEnabledAdmins() == 0)
            throw new BusinessException(HttpStatus.SERVICE_UNAVAILABLE, "REGISTRATION_UNAVAILABLE", "注册暂不可用，请联系管理员");
        UserAccount account = newAccount(username, displayName, password);
        insertNew(account);
        audit(account.getId(), account.getId(), "ACCOUNT_REGISTERED");
        return new AccountView(account.getId(), account.getUsername(), account.getDisplayName(), false);
    }
    @Transactional
    public ManagedAccount rename(String actorId, String targetId, String displayName) {
        requirePlatformAdminForWrite(actorId);
        validateDisplayName(displayName);
        UserAccount account = requireAccount(targetId);
        account.setDisplayName(displayName.trim());
        accounts.updateById(account);
        audit(actorId, targetId, "ACCOUNT_RENAMED");
        return ManagedAccount.from(account);
    }
    @Transactional
    public ManagedAccount setEnabled(String actorId, String targetId, boolean enabled) {
        requirePlatformAdminForWrite(actorId);
        UserAccount account = requireAccountForUpdate(targetId);
        if (!enabled && actorId.equals(targetId)) invalid("SELF_DISABLE", "不能停用当前登录账号");
        if (account.isEnabled() == enabled) return ManagedAccount.from(account);
        if (!enabled && account.isPlatformAdmin() && accounts.countEnabledAdmins() <= 1)
            invalid("LAST_ADMIN", "必须保留至少一个可用的平台管理员");
        if (!enabled && accounts.countSoleManagedProjects(targetId) > 0)
            invalid("SOLE_PROJECT_MANAGER", "请先为其负责的项目指定另一名可用经理");
        if (!enabled && accounts.countOwnedProjects(targetId) > 0)
            invalid("PROJECT_OWNER", "请先转交其负责的项目");
        if (!enabled && accounts.countActiveWorkAssignments(targetId) > 0)
            invalid("ACTIVE_WORK_ASSIGNMENT", "请先转交其负责或待验收的工作项");
        account.setEnabled(enabled);
        account.setCredentialRevision(account.getCredentialRevision() + 1);
        accounts.updateById(account);
        if (!enabled) accounts.cancelUserTodos(targetId);
        audit(actorId, targetId, enabled ? "ACCOUNT_ENABLED" : "ACCOUNT_DISABLED");
        return ManagedAccount.from(account);
    }
    @Transactional
    public ManagedAccount setPlatformAdmin(String actorId, String targetId, boolean admin) {
        requirePlatformAdminForWrite(actorId);
        UserAccount account = requireAccountForUpdate(targetId);
        if (!admin && actorId.equals(targetId)) invalid("SELF_DEMOTION", "不能撤销自己的平台管理员权限");
        if (account.isPlatformAdmin() == admin) return ManagedAccount.from(account);
        if (!admin && account.isEnabled() && accounts.countEnabledAdmins() <= 1)
            invalid("LAST_ADMIN", "必须保留至少一个可用的平台管理员");
        account.setPlatformAdmin(admin);
        accounts.updateById(account);
        audit(actorId, targetId, admin ? "PLATFORM_ADMIN_GRANTED" : "PLATFORM_ADMIN_REVOKED");
        return ManagedAccount.from(account);
    }
    @Transactional
    public void resetPassword(String actorId, String targetId, String password) {
        requirePlatformAdminForWrite(actorId);
        validatePassword(password);
        UserAccount account = requireAccountForUpdate(targetId);
        account.setPasswordHash(passwords.encode(password));
        account.setCredentialRevision(account.getCredentialRevision() + 1);
        accounts.updateById(account);
        audit(actorId, targetId, "PASSWORD_RESET");
    }
    @Transactional
    public void changePassword(String actorId, String currentPassword, String nextPassword) {
        UserAccount account = requireAccountForUpdate(actorId);
        if (!account.isEnabled()) throw new BusinessException(HttpStatus.UNAUTHORIZED, "UNAUTHENTICATED", "请重新登录");
        if (!passwords.matches(currentPassword, account.getPasswordHash()))
            throw new BusinessException(HttpStatus.BAD_REQUEST, "PASSWORD_MISMATCH", "当前密码不正确");
        validatePassword(nextPassword);
        if (passwords.matches(nextPassword, account.getPasswordHash())) invalid("PASSWORD_UNCHANGED", "新密码不能与当前密码相同");
        account.setPasswordHash(passwords.encode(nextPassword));
        account.setCredentialRevision(account.getCredentialRevision() + 1);
        accounts.updateById(account);
        audit(actorId, actorId, "PASSWORD_CHANGED");
    }
    public boolean isEnabledAccount(String id) {
        UserAccount account = accounts.selectById(id);
        return account != null && account.isEnabled();
    }
    private UserAccount requireAccount(String id) {
        UserAccount account = accounts.selectById(id);
        if (account == null) throw BusinessException.notFound();
        return account;
    }
    private UserAccount requireAccountForUpdate(String id) {
        UserAccount account = accounts.lockById(id);
        if (account == null) throw BusinessException.notFound();
        return account;
    }
    private void audit(String actorId, String targetId, String action) {
        accounts.audit(UUID.randomUUID().toString(), actorId, targetId, action, Instant.now());
    }
    private UserAccount newAccount(String username, String displayName, String password) {
        String normalized = normalizeUsername(username);
        if (!normalized.matches("[a-z0-9]{3,64}"))
            invalid("USERNAME_INVALID", "用户名需为 3 至 64 位字母或数字");
        validateDisplayName(displayName);
        validatePassword(password);
        if (accounts.findByUsername(normalized) != null)
            throw new BusinessException(HttpStatus.CONFLICT, "USERNAME_TAKEN", "用户名已被使用");
        UserAccount account = new UserAccount();
        account.setId(UUID.randomUUID().toString());
        account.setUsername(normalized);
        account.setDisplayName(displayName.trim());
        account.setPasswordHash(passwords.encode(password));
        account.setEnabled(true);
        account.setPlatformAdmin(false);
        account.setCreatedAt(Instant.now());
        return account;
    }
    private void insertNew(UserAccount account) {
        try {
            accounts.insert(account);
        } catch (DuplicateKeyException ex) {
            throw new BusinessException(HttpStatus.CONFLICT, "USERNAME_TAKEN", "用户名已被使用");
        }
    }
    private static void validateDisplayName(String value) {
        if (value == null || value.isBlank() || value.trim().length() > 100) invalid("DISPLAY_NAME_INVALID", "姓名应为 1 至 100 个字符");
    }
    private static void validatePassword(String value) {
        if (value == null || value.length() < 6 || value.getBytes(StandardCharsets.UTF_8).length > 72)
            invalid("PASSWORD_INVALID", "密码至少 6 个字符，且不超过 72 字节");
    }
    private static void invalid(String code, String message) {
        throw new BusinessException(HttpStatus.BAD_REQUEST, code, message);
    }
    @Transactional
    public void bootstrap(String username, String password, String displayName) {
        String normalized = normalizeUsername(username);
        if (!normalized.matches("[a-z0-9]{3,64}") || password == null || password.length() < 6 || password.getBytes(StandardCharsets.UTF_8).length > 72 || displayName == null || displayName.isBlank() || displayName.length() > 100) {
            throw new IllegalArgumentException("Bootstrap requires a valid username, display name, and a password of 6-72 characters");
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
    public record ManagedAccount(String id, String username, String displayName, boolean enabled,
                                 boolean platformAdmin, Instant createdAt) {
        static ManagedAccount from(UserAccount account) {
            return new ManagedAccount(account.getId(), account.getUsername(), account.getDisplayName(),
                    account.isEnabled(), account.isPlatformAdmin(), account.getCreatedAt());
        }
    }
    public record AccountOption(String id, String username, String displayName) {}
}
