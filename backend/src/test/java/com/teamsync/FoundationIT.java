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
import java.net.CookiePolicy;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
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
}
