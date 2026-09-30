package com.teamsync.development;

import com.teamsync.identity.persistence.UserAccount;
import com.teamsync.identity.persistence.UserAccountMapper;
import com.teamsync.project.persistence.ProjectMapper;
import com.teamsync.project.persistence.ProjectRow;
import org.springframework.context.annotation.Profile;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

/** Explicit development fixtures; never enabled by normal application startup. */
@Service
@Profile("development")
public class DevelopmentAccounts {
    public static final String PROJECT_ID = "9b51d87c-6cf1-4e03-9d49-6b2a7c65a820";
    private static final String PASSWORD = "123456";
    private static final List<AccountSpec> ACCOUNTS = List.of(
            new AccountSpec("admin", "管理员", true, "MANAGER"),
            new AccountSpec("kaifa", "开发", false, "DEVELOPMENT"),
            new AccountSpec("ceshi", "测试", false, "TEST"),
            new AccountSpec("chanpin", "产品", false, "PRODUCT"),
            new AccountSpec("ui", "UI", false, "DESIGN"),
            new AccountSpec("xiangmu", "项目经理", false, "MANAGER"));
    private final UserAccountMapper accounts;
    private final ProjectMapper projects;
    private final DevelopmentDataMapper development;
    private final PasswordEncoder passwords;

    public DevelopmentAccounts(UserAccountMapper accounts, ProjectMapper projects,
            DevelopmentDataMapper development, PasswordEncoder passwords) {
        this.accounts = accounts; this.projects = projects;
        this.development = development; this.passwords = passwords;
    }

    @Transactional
    public boolean initialize(boolean resetPasswords) {
        if (accounts.lockBootstrap() == null) throw new IllegalStateException("请先完成数据库迁移");
        boolean initialized = development.countProject(PROJECT_ID) != 0;
        if (initialized && !resetPasswords) return false;
        Instant now = Instant.now();
        List<UserAccount> members = new ArrayList<>();
        for (AccountSpec spec : ACCOUNTS) {
            UserAccount account = accounts.findByUsername(spec.username());
            boolean created = account == null;
            if (created) {
                account = new UserAccount();
                account.setId(UUID.randomUUID().toString());
                account.setUsername(spec.username());
                account.setCreatedAt(now);
            }
            // First initialization aligns only these six named accounts; IDs and references survive.
            // Later explicit resets change passwords only, preserving roles and enabled states.
            if (created || !initialized) {
                account.setDisplayName(spec.displayName());
                account.setEnabled(true);
                account.setPlatformAdmin(spec.admin());
            }
            account.setPasswordHash(passwords.encode(PASSWORD));
            if (!created) account.setCredentialRevision(account.getCredentialRevision() + 1);
            if (created) accounts.insert(account); else accounts.updateById(account);
            members.add(account);
        }
        if (!initialized) {
            String adminId = members.getFirst().getId();
            projects.insert(new ProjectRow(PROJECT_ID, null, "TSDEV", "TeamSync 开发项目",
                    "供开发环境登录与角色联调使用的初始项目。", 2, "PLANNING", adminId, null, now, 0));
            for (int i = 0; i < members.size(); i++) {
                projects.addMember(PROJECT_ID, members.get(i).getId(), now);
                projects.addRole(PROJECT_ID, members.get(i).getId(), ACCOUNTS.get(i).role());
            }
            projects.recordCreated(UUID.randomUUID().toString(), PROJECT_ID, adminId, now);
        }
        return true;
    }
    private record AccountSpec(String username, String displayName, boolean admin, String role) {}
}
