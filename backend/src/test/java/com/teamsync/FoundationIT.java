package com.teamsync;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.identity.persistence.UserAccountMapper;
import com.teamsync.project.persistence.ProjectMapper;
import com.teamsync.development.DevelopmentAccounts;
import com.teamsync.development.DevelopmentDataMapper;
import org.springframework.context.ApplicationContext;
import org.springframework.transaction.PlatformTransactionManager;
import org.springframework.transaction.support.TransactionTemplate;
import org.flywaydb.core.Flyway;
import org.junit.jupiter.api.BeforeAll;
import org.junit.jupiter.api.AfterAll;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.TestInstance;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.dao.DataIntegrityViolationException;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.crypto.password.PasswordEncoder;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.test.context.ActiveProfilesResolver;
import org.springframework.test.context.DynamicPropertyRegistry;
import org.springframework.test.context.DynamicPropertySource;
import tools.jackson.databind.JsonNode;
import tools.jackson.databind.json.JsonMapper;
import java.net.CookieManager;
import java.io.ByteArrayOutputStream;
import java.awt.image.BufferedImage;
import javax.imageio.ImageIO;
import java.net.CookiePolicy;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Comparator;
import java.sql.Timestamp;
import java.time.Instant;
import java.util.Map;
import java.util.UUID;
import static org.assertj.core.api.Assertions.*;

@SpringBootTest(webEnvironment = SpringBootTest.WebEnvironment.RANDOM_PORT, properties = {
        "spring.flyway.enabled=true", "spring.flyway.init-sqls=SELECT 1", "teamsync.bootstrap.enabled=false",
        "teamsync.secure-cookie=false", "spring.session.jdbc.cleanup-cron=-" })
@ActiveProfiles(resolver = FoundationIT.DatabaseProfile.class)
@TestInstance(TestInstance.Lifecycle.PER_CLASS)
class FoundationIT {
    static final JsonMapper JSON = JsonMapper.builder().build();
    static final String PASSWORD = "local-test&password=only";
    static final Path TEST_FILES = Path.of(System.getProperty("java.io.tmpdir"), "teamsync-test-files-" + UUID.randomUUID());
    @Autowired JdbcTemplate jdbc;
    @Autowired PasswordEncoder passwords;
    @Autowired IdentityService identities;
    @Autowired Flyway flyway;
    @Autowired UserAccountMapper accounts;
    @Autowired ProjectMapper projects;
    @Autowired DevelopmentDataMapper development;
    @Autowired PlatformTransactionManager transactions;
    @Autowired ApplicationContext context;
    @Value("${local.server.port}") int port;
    String adminId;
    String memberId;

    public static class DatabaseProfile implements ActiveProfilesResolver {
        @Override public String[] resolve(Class<?> testClass) {
            String vendor = required("TEAMSYNC_TEST_DATABASE");
            if (!vendor.equals("postgresql") && !vendor.equals("mysql")) throw new IllegalArgumentException("Unknown test database");
            return new String[]{vendor};
        }
    }
    static String required(String key) {
        String value = System.getenv(key);
        if (value == null || value.isBlank()) throw new IllegalStateException("Missing isolated test setting: " + key);
        return value;
    }
    @DynamicPropertySource
    static void database(DynamicPropertyRegistry registry) {
        String url = required("TEAMSYNC_TEST_DB_URL");
        URI uri = URI.create(url.substring("jdbc:".length()));
        if (!("127.0.0.1".equals(uri.getHost()) || "localhost".equals(uri.getHost())) || !uri.getPath().startsWith("/teamsync_test_")) {
            throw new IllegalArgumentException("Integration tests only run against a loopback teamsync_test_* database");
        }
        registry.add("spring.datasource.url", () -> url);
        registry.add("spring.datasource.username", () -> required("TEAMSYNC_TEST_DB_USERNAME"));
        registry.add("spring.datasource.password", () -> System.getenv().getOrDefault("TEAMSYNC_TEST_DB_PASSWORD", ""));
        registry.add("spring.flyway.url", () -> url);
        registry.add("spring.flyway.user", () -> required("TEAMSYNC_TEST_DB_USERNAME"));
        registry.add("spring.flyway.password", () -> System.getenv().getOrDefault("TEAMSYNC_TEST_DB_PASSWORD", ""));
        registry.add("teamsync.files.directory", () -> TEST_FILES.toString());
    }
    @AfterAll void cleanTestFiles() throws Exception {
        if (Files.exists(TEST_FILES)) try (var paths = Files.walk(TEST_FILES)) {
            for (Path path : paths.sorted(Comparator.reverseOrder()).toList()) Files.deleteIfExists(path);
        }
    }
    @BeforeAll void seedIsolatedAccounts() {
        identities.bootstrap("platform", PASSWORD, "测试管理员");
        adminId = jdbc.queryForObject("SELECT id FROM ts_user WHERE username='platform'", String.class);
        memberId = account("member", false);
        account("otheradmin", true);
    }
    String account(String username, boolean admin) {
        String id = UUID.randomUUID().toString();
        jdbc.update("INSERT INTO ts_user(id,username,display_name,password_hash,enabled,platform_admin,created_at) VALUES (?,?,?,?,?,?,?)",
                id, username, username, passwords.encode(PASSWORD), true, admin, Timestamp.from(Instant.now()));
        return id;
    }
    HttpClient client() { return HttpClient.newBuilder().cookieHandler(new CookieManager(null, CookiePolicy.ACCEPT_ALL)).build(); }
    HttpResponse<String> request(HttpClient client, String method, String path, String body, String contentType, JsonNode csrf) throws Exception {
        var builder = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path)).header("Accept", "application/json");
        if (csrf != null) builder.header(csrf.get("headerName").asText(), csrf.get("token").asText());
        if (contentType != null) builder.header("Content-Type", contentType);
        builder.method(method, body == null ? HttpRequest.BodyPublishers.noBody() : HttpRequest.BodyPublishers.ofString(body));
        return client.send(builder.build(), HttpResponse.BodyHandlers.ofString());
    }
    JsonNode data(HttpResponse<String> response) { return JSON.readTree(response.body()).get("data"); }
    JsonNode csrf(HttpClient client) throws Exception {
        var response = request(client, "GET", "/api/v1/auth/csrf", null, null, null);
        assertThat(response.statusCode()).isEqualTo(200);
        return data(response);
    }
    HttpClient login(String username) throws Exception { return login(username, PASSWORD); }
    HttpClient login(String username, String password) throws Exception {
        HttpClient client = client();
        var response = request(client, "POST", "/api/v1/auth/login",
                "username=" + username + "&password=" + URLEncoder.encode(password, StandardCharsets.UTF_8),
                "application/x-www-form-urlencoded", csrf(client));
        assertThat(response.statusCode()).isEqualTo(204);
        return client;
    }
    JsonNode createProject(HttpClient client) throws Exception {
        String key = "T" + UUID.randomUUID().toString().replace("-", "").substring(0, 9);
        var response = request(client, "POST", "/api/v1/projects", JSON.writeValueAsString(Map.of("key", key, "name", "集成测试项目", "priority", 2)), "application/json", csrf(client));
        assertThat(response.statusCode()).withFailMessage(response.body()).isEqualTo(201);
        return data(response).get("project");
    }
    @Test void anonymousReadsAndUnprotectedWritesAreRejected() throws Exception {
        var anonymous = request(client(), "GET", "/api/v1/projects", null, null, null);
        assertThat(anonymous.statusCode()).isEqualTo(401);
        assertThat(JSON.readTree(anonymous.body()).get("code").asText()).isEqualTo("UNAUTHENTICATED");
        var write = request(client(), "POST", "/api/v1/auth/login", "username=platform&password=wrong", "application/x-www-form-urlencoded", null);
        assertThat(write.statusCode()).isEqualTo(403);
    }
    @Test void sessionLoginLogoutAndPasswordErasureWork() throws Exception {
        var client = login("platform");
        var me = request(client, "GET", "/api/v1/auth/me", null, null, null);
        assertThat(data(me).get("id").asText()).isEqualTo(adminId);
        assertThat(me.body()).doesNotContain("password", "$2a$", "$2b$");
        var logout = request(client, "POST", "/api/v1/auth/logout", null, "application/json", csrf(client));
        assertThat(logout.statusCode()).isEqualTo(204);
        assertThat(request(client, "GET", "/api/v1/auth/me", null, null, null).statusCode()).isEqualTo(401);
    }
    @Test void projectCreationCommitsMembershipRoleAndAuditTogether() throws Exception {
        var client = login("platform");
        JsonNode project = createProject(client);
        String id = project.get("id").asText();
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_project_member WHERE project_id=? AND user_id=?", Long.class, id, adminId)).isEqualTo(1);
        assertThat(jdbc.queryForObject("SELECT role_code FROM ts_project_role WHERE project_id=? AND user_id=?", String.class, id, adminId)).isEqualTo("MANAGER");
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_audit_event WHERE project_id=?", Long.class, id)).isEqualTo(1);
        var duplicate = request(client, "POST", "/api/v1/projects", JSON.writeValueAsString(Map.of("key", project.get("projectKey").asText(), "name", "重复项目", "priority", 2)), "application/json", csrf(client));
        assertThat(duplicate.statusCode()).isEqualTo(409);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_project WHERE project_key=?", Long.class, project.get("projectKey").asText())).isEqualTo(1);
    }
    @Test void platformAdminDoesNotBypassProjectIsolation() throws Exception {
        JsonNode project = createProject(login("platform"));
        var outsider = login("otheradmin");
        var detail = request(outsider, "GET", "/api/v1/projects/" + project.get("id").asText(), null, null, null);
        assertThat(detail.statusCode()).isEqualTo(404);
        var list = request(outsider, "GET", "/api/v1/projects", null, null, null);
        assertThat(data(list).get("total").asLong()).isZero();
    }
    @Test void membershipRevocationTakesEffectWithinAnExistingSession() throws Exception {
        String id = createProject(login("platform")).get("id").asText();
        jdbc.update("INSERT INTO ts_project_member(project_id,user_id,joined_at) VALUES (?,?,?)", id, memberId, Timestamp.from(Instant.now()));
        jdbc.update("INSERT INTO ts_project_role(project_id,user_id,role_code) VALUES (?,?,?)", id, memberId, "PRODUCT");
        jdbc.update("INSERT INTO ts_project_role(project_id,user_id,role_code) VALUES (?,?,?)", id, memberId, "DEVELOPMENT");
        var member = login("member");
        var detail = request(member, "GET", "/api/v1/projects/" + id, null, null, null);
        assertThat(detail.statusCode()).isEqualTo(200);
        assertThat(data(detail).get("roles").size()).isEqualTo(2);
        var create = request(member, "POST", "/api/v1/projects", JSON.writeValueAsString(Map.of("key", "DENIED", "name", "无权创建", "priority", 2)), "application/json", csrf(member));
        assertThat(create.statusCode()).isEqualTo(403);
        jdbc.update("DELETE FROM ts_project_role WHERE project_id=? AND user_id=?", id, memberId);
        jdbc.update("DELETE FROM ts_project_member WHERE project_id=? AND user_id=?", id, memberId);
        assertThat(request(member, "GET", "/api/v1/projects/" + id, null, null, null).statusCode()).isEqualTo(404);
    }
    @Test void disabledAccountsLoseExistingSessions() throws Exception {
        String id = account("disabled", false);
        var client = login("disabled");
        jdbc.update("UPDATE ts_user SET enabled=? WHERE id=?", false, id);
        assertThat(request(client, "GET", "/api/v1/projects", null, null, null).statusCode()).isEqualTo(401);
    }
    @Test void subsystemGrantsCannotReferToAnotherProjectsSubsystem() throws Exception {
        var admin = login("platform");
        String a = createProject(admin).get("id").asText();
        String b = createProject(admin).get("id").asText();
        String sub = UUID.randomUUID().toString();
        jdbc.update("INSERT INTO ts_subsystem(id,project_id,name,restricted) VALUES (?,?,?,?)", sub, a, "子系统 A", true);
        assertThatThrownBy(() -> jdbc.update("INSERT INTO ts_subsystem_member(project_id,subsystem_id,user_id) VALUES (?,?,?)", b, sub, adminId))
                .isInstanceOf(DataIntegrityViolationException.class);
    }
    @Test void invalidParametersAndUnknownRoutesAreClientErrors() throws Exception {
        var client = login("platform");
        assertThat(request(client, "GET", "/api/v1/projects?size=invalid", null, null, null).statusCode()).isEqualTo(400);
        assertThat(request(client, "GET", "/api/v1/projects?size=101", null, null, null).statusCode()).isEqualTo(400);
        assertThat(request(client, "GET", "/api/v1/not-found", null, null, null).statusCode()).isEqualTo(404);
        var unsupported = request(client, "POST", "/api/v1/projects/unknown", "{}", "application/json", csrf(client));
        assertThat(unsupported.statusCode()).isEqualTo(405);
        assertThat(unsupported.headers().firstValue("Allow").orElse("")).contains("GET");
    }
    @Test void normalStartupDoesNotEnableDevelopmentAccounts() {
        assertThat(context.getBeansOfType(DevelopmentAccounts.class)).isEmpty();
        assertThat(context.containsBean("developmentAccountsRunner")).isFalse();
        assertThatThrownBy(() -> identities.bootstrap("admin", "123456", "管理员"))
                .isInstanceOf(IllegalArgumentException.class);
    }
    @Test void developmentAccountsInitializeAtomicallyAndPreserveLaterChanges() throws Exception {
        var seeder = new DevelopmentAccounts(accounts, projects, development, passwords);
        var transaction = new TransactionTemplate(transactions);
        String existingAdmin = account("admin", true);
        String oldHash = accounts.findByUsername("admin").getPasswordHash();
        String unrelatedHash = accounts.findByUsername("member").getPasswordHash();
        long usersBefore = accounts.countAccounts();
        String collision = UUID.randomUUID().toString();
        jdbc.update("INSERT INTO ts_project(id,project_key,name,description,priority,status,owner_id,created_at,revision) VALUES (?,?,?,?,?,?,?,?,?)",
                collision, "TSDEV", "保留的既有项目", "", 2, "PLANNING", adminId, Timestamp.from(Instant.now()), 0);
        assertThatThrownBy(() -> transaction.execute(status -> seeder.initialize(false))).isInstanceOf(DataIntegrityViolationException.class);
        assertThat(accounts.countAccounts()).isEqualTo(usersBefore);
        assertThat(accounts.findByUsername("admin").getPasswordHash()).isEqualTo(oldHash);
        jdbc.update("DELETE FROM ts_project WHERE id=?", collision);
        assertThat(transaction.<Boolean>execute(status -> seeder.initialize(false))).isTrue();
        assertThat(accounts.findByUsername("admin").getId()).isEqualTo(existingAdmin);
        var expectedRoles = Map.of("admin", "MANAGER", "kaifa", "DEVELOPMENT", "ceshi", "TEST", "chanpin", "PRODUCT", "ui", "DESIGN", "xiangmu", "MANAGER");
        for (var entry : expectedRoles.entrySet()) {
            var account = accounts.findByUsername(entry.getKey());
            assertThat(account.getPasswordHash()).isNotEqualTo("123456");
            assertThat(passwords.matches("123456", account.getPasswordHash())).isTrue();
            var client = login(entry.getKey(), "123456");
            var me = data(request(client, "GET", "/api/v1/auth/me", null, null, null));
            assertThat(me.get("platformAdmin").asBoolean()).isEqualTo(entry.getKey().equals("admin"));
            var detail = request(client, "GET", "/api/v1/projects/" + DevelopmentAccounts.PROJECT_ID, null, null, null);
            assertThat(detail.statusCode()).isEqualTo(200);
            assertThat(data(detail).get("roles").get(0).asText()).isEqualTo(entry.getValue());
            if (!entry.getKey().equals("admin")) {
                var denied = request(client, "POST", "/api/v1/projects", "{\"key\":\"DENIED\",\"name\":\"无权创建\",\"priority\":2}", "application/json", csrf(client));
                assertThat(denied.statusCode()).isEqualTo(403);
            }
        }
        assertThat(request(login("otheradmin"), "GET", "/api/v1/projects/" + DevelopmentAccounts.PROJECT_ID, null, null, null).statusCode()).isEqualTo(404);
        String privateProject = createProject(login("admin", "123456")).get("id").asText();
        assertThat(request(login("kaifa", "123456"), "GET", "/api/v1/projects/" + privateProject, null, null, null).statusCode()).isEqualTo(404);
        String changedHash = passwords.encode("changed-development-password");
        jdbc.update("UPDATE ts_user SET password_hash=? WHERE username='kaifa'", changedHash);
        jdbc.update("UPDATE ts_user SET enabled=? WHERE username='ceshi'", false);
        String uiId = accounts.findByUsername("ui").getId();
        jdbc.update("DELETE FROM ts_project_role WHERE project_id=? AND user_id=?", DevelopmentAccounts.PROJECT_ID, uiId);
        jdbc.update("DELETE FROM ts_project_member WHERE project_id=? AND user_id=?", DevelopmentAccounts.PROJECT_ID, uiId);
        long usersAfter = accounts.countAccounts();
        assertThat(transaction.<Boolean>execute(status -> seeder.initialize(false))).isFalse();
        assertThat(accounts.countAccounts()).isEqualTo(usersAfter);
        assertThat(accounts.findByUsername("kaifa").getPasswordHash()).isEqualTo(changedHash);
        assertThat(accounts.findByUsername("ceshi").isEnabled()).isFalse();
        assertThat(transaction.<Boolean>execute(status -> seeder.initialize(true))).isTrue();
        login("kaifa", "123456");
        assertThat(accounts.findByUsername("admin").getId()).isEqualTo(existingAdmin);
        assertThat(accounts.findByUsername("ceshi").isEnabled()).isFalse();
        assertThat(projects.findVisible(DevelopmentAccounts.PROJECT_ID, uiId)).isNull();
        assertThat(accounts.findByUsername("member").getPasswordHash()).isEqualTo(unrelatedHash);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_audit_event WHERE project_id=?", Long.class, DevelopmentAccounts.PROJECT_ID)).isEqualTo(1);
    }
    @Test void migrationsAreRepeatableWithoutReapplyingVersions() {
        assertThat(flyway.migrate().migrationsExecuted).isZero();
        assertThat(flyway.validateWithResult().validationSuccessful).isTrue();
    }
    @Test void realAccountsCanBeManagedAndPasswordChangesRevokeSessions() throws Exception {
        var admin = login("platform");
        String username = "user" + UUID.randomUUID().toString().substring(0, 8);
        var created = request(admin, "POST", "/api/v1/users", JSON.writeValueAsString(Map.of(
                "username", username, "displayName", "真实成员", "password", "initial-password-123")), "application/json", csrf(admin));
        assertThat(created.statusCode()).withFailMessage(created.body()).isEqualTo(201);
        String id = data(created).get("id").asText();
        assertThat(created.body()).doesNotContain("initial-password-123", "passwordHash");
        assertThat(request(login("member"), "GET", "/api/v1/users", null, null, null).statusCode()).isEqualTo(403);
        assertThat(data(request(admin, "GET", "/api/v1/users", null, null, null)).get("total").asLong()).isGreaterThan(0);
        var user = login(username, "initial-password-123");
        var wrong = request(user, "POST", "/api/v1/auth/change-password", JSON.writeValueAsString(Map.of(
                "currentPassword", "wrong-password", "newPassword", "updated-password-456")), "application/json", csrf(user));
        assertThat(wrong.statusCode()).isEqualTo(400);
        var changed = request(user, "POST", "/api/v1/auth/change-password", JSON.writeValueAsString(Map.of(
                "currentPassword", "initial-password-123", "newPassword", "updated-password-456")), "application/json", csrf(user));
        assertThat(changed.statusCode()).withFailMessage(changed.body()).isEqualTo(204);
        assertThat(request(user, "GET", "/api/v1/auth/me", null, null, null).statusCode()).isEqualTo(401);
        user = login(username, "updated-password-456");
        assertThat(request(admin, "POST", "/api/v1/users/" + id + "/reset-password", "{\"password\":\"reset-password-789\"}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(204);
        assertThat(request(user, "GET", "/api/v1/auth/me", null, null, null).statusCode()).isEqualTo(401);
        assertThat(request(admin, "PUT", "/api/v1/users/" + id + "/enabled", "{\"enabled\":false}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        var disabledLogin = client();
        var denied = request(disabledLogin, "POST", "/api/v1/auth/login", "username=" + username + "&password=reset-password-789",
                "application/x-www-form-urlencoded", csrf(disabledLogin));
        assertThat(denied.statusCode()).isEqualTo(401);
        assertThat(request(admin, "PUT", "/api/v1/users/" + id + "/enabled", "{\"enabled\":true}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        var active = login(username, "reset-password-789");
        assertThat(request(admin, "PUT", "/api/v1/users/" + id + "/platform-admin", "{\"platformAdmin\":true}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        createProject(active);
        assertThat(request(admin, "PUT", "/api/v1/users/" + id + "/platform-admin", "{\"platformAdmin\":false}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(request(active, "POST", "/api/v1/projects", "{\"key\":\"DENIED\",\"name\":\"无权创建\",\"priority\":2}",
                "application/json", csrf(active)).statusCode()).isEqualTo(403);
        assertThat(request(admin, "PUT", "/api/v1/users/" + id + "/enabled", "{\"enabled\":false}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(400);
        assertThat(request(admin, "PUT", "/api/v1/users/" + adminId + "/enabled", "{\"enabled\":false}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(400);
    }
    @Test void managersCanMaintainMembersAndArchivedProjectsBecomeReadOnly() throws Exception {
        var admin = login("platform");
        String id = createProject(admin).get("id").asText();
        var added = request(admin, "POST", "/api/v1/projects/" + id + "/members",
                JSON.writeValueAsString(Map.of("userId", memberId, "roles", java.util.List.of("PRODUCT"))), "application/json", csrf(admin));
        assertThat(added.statusCode()).withFailMessage(added.body()).isEqualTo(201);
        var member = login("member");
        assertThat(request(member, "GET", "/api/v1/projects/" + id, null, null, null).statusCode()).isEqualTo(200);
        assertThat(request(member, "PUT", "/api/v1/projects/" + id,
                JSON.writeValueAsString(Map.of("name", "越权", "priority", 2, "status", "PLANNING", "ownerId", adminId, "revision", 0)),
                "application/json", csrf(member)).statusCode()).isEqualTo(403);
        var promoted = request(admin, "PUT", "/api/v1/projects/" + id + "/members/" + memberId + "/roles",
                "{\"roles\":[\"MANAGER\"]}", "application/json", csrf(admin));
        assertThat(promoted.statusCode()).isEqualTo(200);
        assertThat(request(member, "DELETE", "/api/v1/projects/" + id + "/members/" + adminId,
                null, null, csrf(member)).statusCode()).isEqualTo(409);
        assertThat(request(admin, "PUT", "/api/v1/projects/" + id,
                JSON.writeValueAsString(Map.of("name", "更名项目", "priority", 1, "status", "ACTIVE", "ownerId", memberId, "revision", 0)),
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(request(admin, "PUT", "/api/v1/projects/" + id,
                JSON.writeValueAsString(Map.of("name", "旧版本", "priority", 1, "status", "ACTIVE", "ownerId", memberId, "revision", 0)),
                "application/json", csrf(admin)).statusCode()).isEqualTo(409);
        assertThat(request(member, "DELETE", "/api/v1/projects/" + id + "/members/" + adminId,
                null, null, csrf(member)).statusCode()).isEqualTo(204);
        assertThat(request(admin, "GET", "/api/v1/projects/" + id, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(member, "DELETE", "/api/v1/projects/" + id + "/members/" + memberId,
                null, null, csrf(member)).statusCode()).isEqualTo(409);
        var archived = request(member, "POST", "/api/v1/projects/" + id + "/archive", "{\"revision\":1}",
                "application/json", csrf(member));
        assertThat(archived.statusCode()).withFailMessage(archived.body()).isEqualTo(200);
        assertThat(data(archived).get("project").get("status").asText()).isEqualTo("ARCHIVED");
        assertThat(request(member, "PUT", "/api/v1/projects/" + id,
                JSON.writeValueAsString(Map.of("name", "归档后编辑", "priority", 2, "status", "ACTIVE", "ownerId", memberId, "revision", 2)),
                "application/json", csrf(member)).statusCode()).isEqualTo(409);
        var restored = request(member, "POST", "/api/v1/projects/" + id + "/restore", "{\"revision\":2}",
                "application/json", csrf(member));
        assertThat(restored.statusCode()).withFailMessage(restored.body()).isEqualTo(200);
        assertThat(data(restored).get("project").get("status").asText()).isEqualTo("ACTIVE");
    }
    @Test void restrictedSubsystemAccessChangesImmediatelyWithGrantsAndMembership() throws Exception {
        var admin = login("platform");
        String id = createProject(admin).get("id").asText();
        String otherId = accounts.findByUsername("otheradmin").getId();
        for (String userId : java.util.List.of(memberId, otherId)) {
            var added = request(admin, "POST", "/api/v1/projects/" + id + "/members",
                    JSON.writeValueAsString(Map.of("userId", userId, "roles", java.util.List.of("TEST"))), "application/json", csrf(admin));
            assertThat(added.statusCode()).withFailMessage(added.body()).isEqualTo(201);
        }
        var created = request(admin, "POST", "/api/v1/projects/" + id + "/subsystems",
                JSON.writeValueAsString(Map.of("name", "受限研发区", "description", "仅授权成员可见", "ownerId", memberId,
                        "restricted", true, "memberIds", java.util.List.of(memberId))), "application/json", csrf(admin));
        assertThat(created.statusCode()).withFailMessage(created.body()).isEqualTo(201);
        String sub = data(created).get("subsystem").get("id").asText();
        assertThat(projects.visibleSubsystem(id, sub, memberId)).isNotNull();
        var member = login("member");
        var outsider = login("otheradmin");
        String path = "/api/v1/projects/" + id + "/subsystems/" + sub;
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(200);
        assertThat(request(outsider, "GET", path, null, null, null).statusCode()).isEqualTo(404);
        assertThat(data(request(outsider, "GET", "/api/v1/projects/" + id + "/subsystems", null, null, null)).size()).isZero();
        assertThat(request(admin, "GET", path, null, null, null).statusCode()).isEqualTo(404);
        assertThat(data(request(admin, "GET", "/api/v1/projects/" + id + "/subsystems/manage", null, null, null)).size()).isEqualTo(1);
        var updated = request(admin, "PUT", path,
                JSON.writeValueAsString(Map.of("name", "受限研发区", "description", "访问已调整", "ownerId", otherId,
                        "restricted", true, "memberIds", java.util.List.of(otherId))), "application/json", csrf(admin));
        assertThat(updated.statusCode()).withFailMessage(updated.body()).isEqualTo(200);
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(outsider, "GET", path, null, null, null).statusCode()).isEqualTo(200);
        assertThat(request(admin, "DELETE", "/api/v1/projects/" + id + "/members/" + otherId,
                null, null, csrf(admin)).statusCode()).isEqualTo(204);
        assertThat(request(outsider, "GET", path, null, null, null).statusCode()).isEqualTo(404);
    }
    @Test void documentPublicationCreatesFixedVersionsAndPermissionFilteredInbox() throws Exception {
        var admin = login("platform");
        String project = createProject(admin).get("id").asText();
        var add = request(admin, "POST", "/api/v1/projects/" + project + "/members",
                JSON.writeValueAsString(Map.of("userId", memberId, "roles", java.util.List.of("DEVELOPMENT"))),
                "application/json", csrf(admin));
        assertThat(add.statusCode()).withFailMessage(add.body()).isEqualTo(201);
        var member = login("member");
        String base = "/api/v1/projects/" + project + "/documents";
        var created = request(admin, "POST", base,
                JSON.writeValueAsString(Map.of("type", "MARKDOWN", "title", "接口协作说明", "body", "# 初稿", "summary", "首轮说明")),
                "application/json", csrf(admin));
        assertThat(created.statusCode()).withFailMessage(created.body()).isEqualTo(201);
        String document = data(created).get("document").get("id").asText();
        String path = base + "/" + document;
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(404);
        for (int revision = 0; revision < 3; revision++) {
            var draft = request(admin, "PUT", path + "/draft",
                    JSON.writeValueAsString(Map.of("revision", revision, "title", "接口协作说明", "summary", "首轮说明",
                            "body", "# 第 " + revision + " 次草稿")), "application/json", csrf(admin));
            assertThat(draft.statusCode()).withFailMessage(draft.body()).isEqualTo(200);
        }
        assertThat(data(request(member, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("unreadNotifications").asInt()).isZero();
        var published = request(admin, "POST", path + "/publish",
                JSON.writeValueAsString(Map.of("revision", 3, "versionLabel", "v1", "changeSummary", "首次正式发布",
                        "confirmUserIds", java.util.List.of(memberId))), "application/json", csrf(admin));
        assertThat(published.statusCode()).withFailMessage(published.body()).isEqualTo(200);
        String v1 = data(published).get("id").asText();
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(200);
        var memberCounts = data(request(member, "GET", "/api/v1/inbox/counts", null, null, null));
        assertThat(memberCounts.get("unreadNotifications").asInt()).isEqualTo(1);
        assertThat(memberCounts.get("openTodos").asInt()).isEqualTo(1);
        String todoId = data(request(member, "GET", "/api/v1/inbox/todos?status=OPEN", null, null, null))
                .get("items").get(0).get("id").asText();
        assertThat(request(member, "POST", "/api/v1/inbox/todos/" + todoId + "/complete",
                null, null, csrf(member)).statusCode()).isEqualTo(204);
        memberCounts = data(request(member, "GET", "/api/v1/inbox/counts", null, null, null));
        assertThat(memberCounts.get("openTodos").asInt()).isZero();
        assertThat(memberCounts.get("unreadNotifications").asInt()).isEqualTo(1);
        assertThat(request(member, "POST", path + "/follow", null, null, csrf(member)).statusCode()).isEqualTo(204);
        assertThat(request(admin, "POST", path + "/publish",
                JSON.writeValueAsString(Map.of("revision", 3, "versionLabel", "v1", "changeSummary", "重复发布")),
                "application/json", csrf(admin)).statusCode()).isEqualTo(409);
        var nextDraft = request(admin, "PUT", path + "/draft",
                JSON.writeValueAsString(Map.of("revision", 4, "title", "接口协作说明 v2", "summary", "更新说明",
                        "body", "# 第二版")), "application/json", csrf(admin));
        assertThat(nextDraft.statusCode()).withFailMessage(nextDraft.body()).isEqualTo(200);
        var v2Response = request(admin, "POST", path + "/publish",
                JSON.writeValueAsString(Map.of("revision", 5, "versionLabel", "v2", "changeSummary", "更新正文")),
                "application/json", csrf(admin));
        assertThat(v2Response.statusCode()).withFailMessage(v2Response.body()).isEqualTo(200);
        assertThat(data(request(member, "GET", path + "/versions/" + v1, null, null, null))
                .get("body").asText()).isEqualTo("# 第 2 次草稿");
        assertThat(data(request(member, "GET", path, null, null, null)).get("currentVersion")
                .get("body").asText()).isEqualTo("# 第二版");
        String key = UUID.randomUUID().toString();
        String commentBody = JSON.writeValueAsString(Map.of("versionId", v1, "body", "请确认旧版约束", "anchorLine", 1, "requestKey", key,
                "mentionUserIds", java.util.List.of(adminId)));
        var comment = request(member, "POST", path + "/comments", commentBody, "application/json", csrf(member));
        assertThat(comment.statusCode()).withFailMessage(comment.body()).isEqualTo(201);
        String commentId = data(comment).get("id").asText();
        assertThat(data(request(member, "POST", path + "/comments", commentBody, "application/json", csrf(member)))
                .get("id").asText()).isEqualTo(commentId);
        assertThat(request(member, "POST", path + "/comments",
                JSON.writeValueAsString(Map.of("versionId", v1, "body", "不同内容", "requestKey", key)),
                "application/json", csrf(member)).statusCode()).isEqualTo(409);
        var reply = request(admin, "POST", path + "/comments",
                JSON.writeValueAsString(Map.of("versionId", v1, "parentId", commentId, "body", "已确认旧版约束",
                        "requestKey", UUID.randomUUID().toString())), "application/json", csrf(admin));
        assertThat(reply.statusCode()).withFailMessage(reply.body()).isEqualTo(201);
        var resolved = request(admin, "POST", path + "/comments/" + commentId + "/resolve",
                "{\"resolved\":true}", "application/json", csrf(admin));
        assertThat(resolved.statusCode()).withFailMessage(resolved.body()).isEqualTo(200);
        assertThat(data(resolved).get("resolved").asBoolean()).isTrue();
        var adminCounts = data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null));
        assertThat(adminCounts.get("unreadNotifications").asInt()).isEqualTo(1);
        assertThat(adminCounts.get("openTodos").asInt()).isEqualTo(1);
        String notificationId = data(request(admin, "GET", "/api/v1/inbox/notifications", null, null, null))
                .get("items").get(0).get("id").asText();
        assertThat(request(admin, "POST", "/api/v1/inbox/notifications/" + notificationId + "/read",
                null, null, csrf(admin)).statusCode()).isEqualTo(204);
        adminCounts = data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null));
        assertThat(adminCounts.get("unreadNotifications").asInt()).isZero();
        assertThat(adminCounts.get("openTodos").asInt()).isEqualTo(1);
        assertThat(request(admin, "DELETE", "/api/v1/projects/" + project + "/members/" + memberId,
                null, null, csrf(admin)).statusCode()).isEqualTo(204);
        assertThat(request(member, "GET", path + "/versions/" + v1, null, null, null).statusCode()).isEqualTo(404);
        assertThat(data(request(member, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isZero();
        assertThat(request(admin, "POST", "/api/v1/projects/" + project + "/archive", "{\"revision\":0}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isZero();
        assertThat(data(request(admin, "GET", "/api/v1/inbox/todos?status=CANCELLED", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(1);
        assertThat(request(admin, "POST", "/api/v1/projects/" + project + "/restore", "{\"revision\":1}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isZero();
    }
    @Test void attachmentsAndOpenApiRespectDocumentAndSubsystemPermissions() throws Exception {
        var admin = login("platform");
        String project = createProject(admin).get("id").asText();
        var add = request(admin, "POST", "/api/v1/projects/" + project + "/members",
                JSON.writeValueAsString(Map.of("userId", memberId, "roles", java.util.List.of("DEVELOPMENT"))),
                "application/json", csrf(admin));
        assertThat(add.statusCode()).isEqualTo(201);
        var subResponse = request(admin, "POST", "/api/v1/projects/" + project + "/subsystems",
                JSON.writeValueAsString(Map.of("name", "私有设计区", "ownerId", adminId, "restricted", true,
                        "memberIds", java.util.List.of(adminId))), "application/json", csrf(admin));
        assertThat(subResponse.statusCode()).withFailMessage(subResponse.body()).isEqualTo(201);
        String subsystem = data(subResponse).get("subsystem").get("id").asText();
        String base = "/api/v1/projects/" + project + "/documents";
        var draft = request(admin, "POST", base,
                JSON.writeValueAsString(Map.of("subsystemId", subsystem, "type", "PROTOTYPE", "title", "交互原型",
                        "linkUrl", "https://example.org/design/latest", "linkKind", "LIVE", "body", "原型说明")),
                "application/json", csrf(admin));
        assertThat(draft.statusCode()).withFailMessage(draft.body()).isEqualTo(201);
        String document = data(draft).get("document").get("id").asText();
        String path = base + "/" + document;
        String boundary = "teamsync" + UUID.randomUUID().toString().replace("-", "");
        String fileBody = "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"proof.pdf\"\r\n"
                + "Content-Type: application/pdf\r\n\r\n%PDF-1.4\nproof\n\r\n--" + boundary + "--\r\n";
        var uploaded = request(admin, "POST", path + "/attachments?revision=0", fileBody,
                "multipart/form-data; boundary=" + boundary, csrf(admin));
        assertThat(uploaded.statusCode()).withFailMessage(uploaded.body()).isEqualTo(201);
        String attachment = data(uploaded).get("id").asText();
        var image = new BufferedImage(1, 1, BufferedImage.TYPE_INT_ARGB);
        var imageBytes = new ByteArrayOutputStream();
        assertThat(ImageIO.write(image, "png", imageBytes)).isTrue();
        String imageBoundary = "teamsync" + UUID.randomUUID().toString().replace("-", "");
        var imageBody = new ByteArrayOutputStream();
        imageBody.write(("--" + imageBoundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"screen.png\"\r\n"
                + "Content-Type: image/png\r\n\r\n").getBytes(StandardCharsets.UTF_8));
        imageBody.write(imageBytes.toByteArray());
        imageBody.write(("\r\n--" + imageBoundary + "--\r\n").getBytes(StandardCharsets.UTF_8));
        JsonNode imageCsrf = csrf(admin);
        var imageRequest = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path + "/attachments?revision=1"))
                .header(imageCsrf.get("headerName").asText(), imageCsrf.get("token").asText())
                .header("Content-Type", "multipart/form-data; boundary=" + imageBoundary)
                .POST(HttpRequest.BodyPublishers.ofByteArray(imageBody.toByteArray())).build();
        var imageUploaded = admin.send(imageRequest, HttpResponse.BodyHandlers.ofString());
        assertThat(imageUploaded.statusCode()).withFailMessage(imageUploaded.body()).isEqualTo(201);
        String imageAttachment = data(imageUploaded).get("id").asText();
        var published = request(admin, "POST", path + "/publish",
                JSON.writeValueAsString(Map.of("revision", 2, "versionLabel", "v1", "changeSummary", "首次发布")),
                "application/json", csrf(admin));
        assertThat(published.statusCode()).withFailMessage(published.body()).isEqualTo(200);
        String publishedVersion = data(published).get("id").asText();
        String download = path + "/attachments/" + attachment + "/download";
        assertThat(request(admin, "GET", download, null, null, null).body()).startsWith("%PDF-1.4");
        assertThat(request(admin, "GET", path + "/attachments/" + attachment + "/preview", null, null, null)
                .statusCode()).isEqualTo(404);
        String preview = path + "/attachments/" + imageAttachment + "/preview";
        var imagePreview = admin.send(HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + preview)).GET().build(),
                HttpResponse.BodyHandlers.ofByteArray());
        assertThat(imagePreview.statusCode()).isEqualTo(200);
        assertThat(imagePreview.headers().firstValue("Content-Type").orElse("")).startsWith("image/png");
        assertThat(imagePreview.body()).startsWith((byte) 0x89, (byte) 'P', (byte) 'N', (byte) 'G');
        var member = login("member");
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(member, "GET", download, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(member, "GET", preview, null, null, null).statusCode()).isEqualTo(404);
        assertThat(data(request(member, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("unreadNotifications").asInt()).isZero();
        String subPath = "/api/v1/projects/" + project + "/subsystems/" + subsystem;
        var grant = request(admin, "PUT", subPath,
                JSON.writeValueAsString(Map.of("name", "私有设计区", "ownerId", adminId, "restricted", true,
                        "memberIds", java.util.List.of(adminId, memberId))), "application/json", csrf(admin));
        assertThat(grant.statusCode()).withFailMessage(grant.body()).isEqualTo(200);
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(200);
        assertThat(request(member, "GET", download, null, null, null).statusCode()).isEqualTo(200);
        assertThat(request(member, "GET", preview, null, null, null).statusCode()).isEqualTo(200);
        var mention = request(admin, "POST", path + "/comments",
                JSON.writeValueAsString(Map.of("versionId", publishedVersion, "body", "请确认设计附件",
                        "requestKey", UUID.randomUUID().toString(), "mentionUserIds", java.util.List.of(memberId))),
                "application/json", csrf(admin));
        assertThat(mention.statusCode()).withFailMessage(mention.body()).isEqualTo(201);
        assertThat(data(request(member, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isEqualTo(1);
        var revoke = request(admin, "PUT", subPath,
                JSON.writeValueAsString(Map.of("name", "私有设计区", "ownerId", adminId, "restricted", true,
                        "memberIds", java.util.List.of(adminId))), "application/json", csrf(admin));
        assertThat(revoke.statusCode()).isEqualTo(200);
        assertThat(request(member, "GET", download, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(member, "GET", preview, null, null, null).statusCode()).isEqualTo(404);
        var regrant = request(admin, "PUT", subPath,
                JSON.writeValueAsString(Map.of("name", "私有设计区", "ownerId", adminId, "restricted", true,
                        "memberIds", java.util.List.of(adminId, memberId))), "application/json", csrf(admin));
        assertThat(regrant.statusCode()).isEqualTo(200);
        assertThat(data(request(member, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isZero();
        assertThat(data(request(member, "GET", "/api/v1/inbox/todos?status=CANCELLED", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(1);

        String yaml = """
                openapi: 3.1.0
                info:
                  title: 研发接口
                  version: 1.0.0
                paths:
                  /ping:
                    get:
                      responses:
                        '200':
                          description: ok
                """;
        var apiDraft = request(admin, "POST", base,
                JSON.writeValueAsString(Map.of("type", "API", "title", "健康接口", "openApiSource", yaml)),
                "application/json", csrf(admin));
        assertThat(apiDraft.statusCode()).withFailMessage(apiDraft.body()).isEqualTo(201);
        String apiDoc = data(apiDraft).get("document").get("id").asText();
        var apiVersion = request(admin, "POST", base + "/" + apiDoc + "/publish",
                JSON.writeValueAsString(Map.of("revision", 0, "versionLabel", "v1", "changeSummary", "导入契约")),
                "application/json", csrf(admin));
        assertThat(apiVersion.statusCode()).withFailMessage(apiVersion.body()).isEqualTo(200);
        String versionId = data(apiVersion).get("id").asText();
        var exported = request(member, "GET", base + "/" + apiDoc + "/versions/" + versionId + "/openapi", null, null, null);
        assertThat(exported.statusCode()).isEqualTo(200);
        assertThat(JSON.readTree(exported.body()).get("openapi").asText()).isEqualTo("3.1.0");
        var invalid = request(admin, "POST", base,
                JSON.writeValueAsString(Map.of("type", "API", "title", "危险外部引用",
                        "openApiSource", "{\"openapi\":\"3.1.0\",\"info\":{\"title\":\"x\",\"version\":\"1\"},\"paths\":{},\"components\":{\"schemas\":{\"X\":{\"$ref\":\"https://example.org/schema\"}}}}")),
                "application/json", csrf(admin));
        assertThat(invalid.statusCode()).withFailMessage(invalid.body()).isEqualTo(400);
    }
}
