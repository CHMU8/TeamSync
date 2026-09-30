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
import java.time.DayOfWeek;
import java.time.LocalDate;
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
    static final Path TEST_FILES = testFilesPath();
    static Path testFilesPath() {
        String configured = System.getenv("TEAMSYNC_TEST_FILE_DIR");
        if (configured == null)
            return Path.of(System.getProperty("java.io.tmpdir"), "teamsync-test-files-" + UUID.randomUUID());
        Path path = Path.of(configured).toAbsolutePath().normalize();
        if (path.getParent() == null || !path.getParent().getFileName().toString().startsWith("teamsync-dbcheck-")
                || !path.getFileName().toString().matches("(postgresql|mysql)-files"))
            throw new IllegalArgumentException("Recovery test files require an isolated teamsync-dbcheck directory");
        return path;
    }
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
        if ("true".equals(System.getenv("TEAMSYNC_KEEP_TEST_FILES"))) return;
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
    HttpResponse<String> multipart(HttpClient client, String method, String path, String payload,
            String fileName, String mimeType, byte[] bytes) throws Exception {
        String boundary = "teamsync" + UUID.randomUUID().toString().replace("-", "");
        var body = new ByteArrayOutputStream();
        body.writeBytes(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"payload\"; filename=\"payload.json\"\r\n"
                + "Content-Type: application/json\r\n\r\n" + payload + "\r\n").getBytes(StandardCharsets.UTF_8));
        body.writeBytes(("--" + boundary + "\r\nContent-Disposition: form-data; name=\"files\"; filename=\""
                + fileName + "\"\r\nContent-Type: " + mimeType + "\r\n\r\n").getBytes(StandardCharsets.UTF_8));
        body.writeBytes(bytes);
        body.writeBytes(("\r\n--" + boundary + "--\r\n").getBytes(StandardCharsets.UTF_8));
        JsonNode token = csrf(client);
        var request = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path))
                .header("Accept", "application/json")
                .header("Content-Type", "multipart/form-data; boundary=" + boundary)
                .header(token.get("headerName").asText(), token.get("token").asText())
                .method(method, HttpRequest.BodyPublishers.ofByteArray(body.toByteArray())).build();
        return client.send(request, HttpResponse.BodyHandlers.ofString());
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
    @Test void registrationRequiresCsrfAndCreatesOnlyAnUnassignedMember() throws Exception {
        String username = "Reg" + UUID.randomUUID().toString().replace("-", "").substring(0, 10);
        var guest = client();
        String body = JSON.writeValueAsString(Map.of("username", username, "displayName", "新同事", "password", "123456"));
        assertThat(request(guest, "POST", "/api/v1/auth/register", body, "application/json", null).statusCode()).isEqualTo(403);
        var invalidName = request(guest, "POST", "/api/v1/auth/register",
                JSON.writeValueAsString(Map.of("username", "bad_name", "displayName", "新同事", "password", "123456")),
                "application/json", csrf(guest));
        assertThat(invalidName.statusCode()).isEqualTo(400);
        assertThat(JSON.readTree(invalidName.body()).get("code").asText()).isEqualTo("USERNAME_INVALID");
        var shortPassword = request(guest, "POST", "/api/v1/auth/register",
                JSON.writeValueAsString(Map.of("username", username, "displayName", "新同事", "password", "12345")),
                "application/json", csrf(guest));
        assertThat(shortPassword.statusCode()).isEqualTo(400);
        var created = request(guest, "POST", "/api/v1/auth/register", body, "application/json", csrf(guest));
        assertThat(created.statusCode()).withFailMessage(created.body()).isEqualTo(201);
        assertThat(data(created).get("username").asText()).isEqualTo(username.toLowerCase());
        assertThat(data(created).get("platformAdmin").asBoolean()).isFalse();
        assertThat(created.body()).doesNotContain("password", "$2a$", "$2b$");
        assertThat(request(guest, "GET", "/api/v1/auth/me", null, null, null).statusCode()).isEqualTo(401);
        var duplicate = request(guest, "POST", "/api/v1/auth/register", body, "application/json", csrf(guest));
        assertThat(duplicate.statusCode()).isEqualTo(409);
        assertThat(JSON.readTree(duplicate.body()).get("code").asText()).isEqualTo("USERNAME_TAKEN");
        var member = login(username.toLowerCase(), "123456");
        assertThat(data(request(member, "GET", "/api/v1/projects", null, null, null)).get("total").asInt()).isZero();
        assertThat(request(member, "GET", "/api/v1/users", null, null, null).statusCode()).isEqualTo(403);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_account_audit WHERE action='ACCOUNT_REGISTERED' AND target_id=(SELECT id FROM ts_user WHERE username=?)", Long.class, username.toLowerCase())).isEqualTo(1);
    }
    @Test void projectCreationCommitsMembershipRoleAndAuditTogether() throws Exception {
        var client = login("platform");
        JsonNode project = createProject(client);
        String id = project.get("id").asText();
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_project_member WHERE project_id=? AND user_id=?", Long.class, id, adminId)).isEqualTo(1);
        assertThat(jdbc.queryForObject("SELECT role_code FROM ts_project_role WHERE project_id=? AND user_id=?", String.class, id, adminId)).isEqualTo("MANAGER");
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_audit_event WHERE project_id=?", Long.class, id)).isEqualTo(1);
        var duplicate = request(client, "POST", "/api/v1/projects", JSON.writeValueAsString(Map.of("name", "集成测试项目")), "application/json", csrf(client));
        assertThat(duplicate.statusCode()).isEqualTo(201);
        assertThat(data(duplicate).get("project").get("projectKey").asText()).isNotEqualTo(project.get("projectKey").asText());
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_project WHERE project_key=?", Long.class, project.get("projectKey").asText())).isEqualTo(1);
    }
    @Test void projectTreeSupportsNestedCreationAutomaticKeysAndInheritedMembers() throws Exception {
        var admin = login("platform");
        var rootResponse = request(admin, "POST", "/api/v1/projects",
                JSON.writeValueAsString(Map.of("name", "浙工业")), "application/json", csrf(admin));
        assertThat(rootResponse.statusCode()).withFailMessage(rootResponse.body()).isEqualTo(201);
        var root = data(rootResponse).get("project");
        String rootId = root.get("id").asText();
        assertThat(root.get("projectKey").asText()).isEqualTo("ZGY");
        assertThat(root.get("parentId").isNull()).isTrue();
        projects.addMember(rootId, memberId, Instant.now());
        projects.addRole(rootId, memberId, "MANAGER");
        var manager = login("member");
        var phaseResponse = request(manager, "POST", "/api/v1/projects",
                JSON.writeValueAsString(Map.of("name", "一期", "parentId", rootId)), "application/json", csrf(manager));
        assertThat(phaseResponse.statusCode()).withFailMessage(phaseResponse.body()).isEqualTo(201);
        var phase = data(phaseResponse).get("project");
        String phaseId = phase.get("id").asText();
        assertThat(phase.get("parentId").asText()).isEqualTo(rootId);
        assertThat(phase.get("projectKey").asText()).isEqualTo("YQ");
        assertThat(phase.get("ownerId").asText()).isEqualTo(memberId);
        assertThat(projects.countMember(phaseId, adminId)).isEqualTo(1);
        assertThat(projects.roles(phaseId, adminId)).contains("MANAGER");
        var systemResponse = request(manager, "POST", "/api/v1/projects",
                JSON.writeValueAsString(Map.of("name", "A系统", "parentId", phaseId)), "application/json", csrf(manager));
        assertThat(systemResponse.statusCode()).withFailMessage(systemResponse.body()).isEqualTo(201);
        var system = data(systemResponse).get("project");
        assertThat(system.get("parentId").asText()).isEqualTo(phaseId);
        assertThat(system.get("projectKey").asText()).isEqualTo("AXT");
        var repeated = request(manager, "POST", "/api/v1/projects",
                JSON.writeValueAsString(Map.of("name", "A系统", "parentId", phaseId)), "application/json", csrf(manager));
        assertThat(data(repeated).get("project").get("projectKey").asText()).isEqualTo("AXT2");
        var tree = data(request(manager, "GET", "/api/v1/projects/tree", null, null, null));
        assertThat(tree.toString()).contains(rootId, phaseId, system.get("id").asText());
        for (JsonNode entry : tree) {
            String id = entry.get("project").get("id").asText();
            if (id.equals(rootId) || id.equals(phaseId))
                assertThat(entry.get("canCreateChild").asBoolean()).isTrue();
        }
        var outsider = login("otheradmin");
        assertThat(request(outsider, "GET", "/api/v1/projects/" + phaseId, null, null, null).statusCode()).isEqualTo(404);
        var rejected = request(outsider, "POST", "/api/v1/projects",
                JSON.writeValueAsString(Map.of("name", "越权子项目", "parentId", phaseId)), "application/json", csrf(outsider));
        assertThat(rejected.statusCode()).isEqualTo(404);
        var parentArchive = request(admin, "POST", "/api/v1/projects/" + rootId + "/archive",
                JSON.writeValueAsString(Map.of("revision", 0)), "application/json", csrf(admin));
        assertThat(parentArchive.statusCode()).isEqualTo(409);
        for (String childId : new String[]{system.get("id").asText(), data(repeated).get("project").get("id").asText()}) {
            assertThat(request(manager, "POST", "/api/v1/projects/" + childId + "/archive",
                    JSON.writeValueAsString(Map.of("revision", 0)), "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        }
        assertThat(request(manager, "POST", "/api/v1/projects/" + phaseId + "/archive",
                JSON.writeValueAsString(Map.of("revision", 0)), "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        assertThat(request(admin, "POST", "/api/v1/projects/" + rootId + "/archive",
                JSON.writeValueAsString(Map.of("revision", 0)), "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        var archivedTree = data(request(manager, "GET", "/api/v1/projects/tree", null, null, null));
        for (JsonNode entry : archivedTree) {
            if (entry.get("project").get("id").asText().equals(rootId))
                assertThat(entry.get("canCreateChild").asBoolean()).isFalse();
        }
        assertThat(request(manager, "POST", "/api/v1/projects/" + phaseId + "/restore",
                JSON.writeValueAsString(Map.of("revision", 1)), "application/json", csrf(manager)).statusCode()).isEqualTo(409);
        assertThat(request(admin, "POST", "/api/v1/projects/" + rootId + "/restore",
                JSON.writeValueAsString(Map.of("revision", 1)), "application/json", csrf(admin)).statusCode()).isEqualTo(200);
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
        assertThatThrownBy(() -> identities.bootstrap("admin", "12345", "管理员"))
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
        var memberBefore = data(request(member, "GET", "/api/v1/inbox/counts", null, null, null));
        int memberUnreadBefore = memberBefore.get("unreadNotifications").asInt();
        int memberOpenBefore = memberBefore.get("openTodos").asInt();
        var adminBefore = data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null));
        int adminUnreadBefore = adminBefore.get("unreadNotifications").asInt();
        int adminOpenBefore = adminBefore.get("openTodos").asInt();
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
                .get("unreadNotifications").asInt()).isEqualTo(memberUnreadBefore);
        var published = request(admin, "POST", path + "/publish",
                JSON.writeValueAsString(Map.of("revision", 3, "versionLabel", "v1", "changeSummary", "首次正式发布",
                        "confirmUserIds", java.util.List.of(memberId))), "application/json", csrf(admin));
        assertThat(published.statusCode()).withFailMessage(published.body()).isEqualTo(200);
        String v1 = data(published).get("id").asText();
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(200);
        var memberCounts = data(request(member, "GET", "/api/v1/inbox/counts", null, null, null));
        assertThat(memberCounts.get("unreadNotifications").asInt()).isEqualTo(memberUnreadBefore + 1);
        assertThat(memberCounts.get("openTodos").asInt()).isEqualTo(memberOpenBefore + 1);
        String todoId = data(request(member, "GET", "/api/v1/inbox/todos?status=OPEN", null, null, null))
                .get("items").get(0).get("id").asText();
        assertThat(request(member, "POST", "/api/v1/inbox/todos/" + todoId + "/complete",
                null, null, csrf(member)).statusCode()).isEqualTo(204);
        memberCounts = data(request(member, "GET", "/api/v1/inbox/counts", null, null, null));
        assertThat(memberCounts.get("openTodos").asInt()).isEqualTo(memberOpenBefore);
        assertThat(memberCounts.get("unreadNotifications").asInt()).isEqualTo(memberUnreadBefore + 1);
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
        assertThat(adminCounts.get("unreadNotifications").asInt()).isEqualTo(adminUnreadBefore + 1);
        assertThat(adminCounts.get("openTodos").asInt()).isEqualTo(adminOpenBefore + 1);
        String notificationId = data(request(admin, "GET", "/api/v1/inbox/notifications", null, null, null))
                .get("items").get(0).get("id").asText();
        assertThat(request(admin, "POST", "/api/v1/inbox/notifications/" + notificationId + "/read",
                null, null, csrf(admin)).statusCode()).isEqualTo(204);
        adminCounts = data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null));
        assertThat(adminCounts.get("unreadNotifications").asInt()).isEqualTo(adminUnreadBefore);
        assertThat(adminCounts.get("openTodos").asInt()).isEqualTo(adminOpenBefore + 1);
        assertThat(request(admin, "DELETE", "/api/v1/projects/" + project + "/members/" + memberId,
                null, null, csrf(admin)).statusCode()).isEqualTo(204);
        assertThat(request(member, "GET", path + "/versions/" + v1, null, null, null).statusCode()).isEqualTo(404);
        assertThat(data(request(member, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isEqualTo(memberOpenBefore);
        assertThat(request(admin, "POST", "/api/v1/projects/" + project + "/archive", "{\"revision\":0}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isEqualTo(adminOpenBefore);
        assertThat(data(request(admin, "GET", "/api/v1/inbox/todos?status=CANCELLED", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(1);
        assertThat(request(admin, "POST", "/api/v1/projects/" + project + "/restore", "{\"revision\":1}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(data(request(admin, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("openTodos").asInt()).isEqualTo(adminOpenBefore);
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
        var memberBefore = data(request(member, "GET", "/api/v1/inbox/counts", null, null, null));
        int unreadBefore = memberBefore.get("unreadNotifications").asInt();
        int openBefore = memberBefore.get("openTodos").asInt();
        int cancelledBefore = data(request(member, "GET", "/api/v1/inbox/todos?status=CANCELLED", null, null, null))
                .get("total").asInt();
        assertThat(request(member, "GET", path, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(member, "GET", download, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(member, "GET", preview, null, null, null).statusCode()).isEqualTo(404);
        assertThat(data(request(member, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("unreadNotifications").asInt()).isEqualTo(unreadBefore);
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
                .get("openTodos").asInt()).isEqualTo(openBefore + 1);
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
                .get("openTodos").asInt()).isEqualTo(openBefore);
        assertThat(data(request(member, "GET", "/api/v1/inbox/todos?status=CANCELLED", null, null, null))
                .get("total").asInt()).isEqualTo(cancelledBefore + 1);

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
    @Test void requirementTaskAndBugMoveThroughAssignmentFixAndRegression() throws Exception {
        var manager = login("platform");
        String project = createProject(manager).get("id").asText();
        String productId = account("prod" + UUID.randomUUID().toString().substring(0, 8), false);
        String developerId = account("dev" + UUID.randomUUID().toString().substring(0, 8), false);
        String testerId = account("test" + UUID.randomUUID().toString().substring(0, 8), false);
        String productName = accounts.selectById(productId).getUsername();
        String developerName = accounts.selectById(developerId).getUsername();
        String testerName = accounts.selectById(testerId).getUsername();
        for (var entry : Map.of(productId, "PRODUCT", developerId, "DEVELOPMENT", testerId, "TEST").entrySet()) {
            var add = request(manager, "POST", "/api/v1/projects/" + project + "/members",
                    JSON.writeValueAsString(Map.of("userId", entry.getKey(), "roles", java.util.List.of(entry.getValue()))),
                    "application/json", csrf(manager));
            assertThat(add.statusCode()).withFailMessage(add.body()).isEqualTo(201);
        }
        var product = login(productName);
        var developer = login(developerName);
        var tester = login(testerName);
        String base = "/api/v1/projects/" + project + "/work-items";
        var requirement = request(product, "POST", base,
                JSON.writeValueAsString(Map.of("type", "REQUIREMENT", "title", "新增预约入口",
                        "description", "提供预约入口和权限提示", "acceptanceCriteria", "有权限成员可完成预约",
                        "priority", 1, "ownerId", productId)), "application/json", csrf(product));
        assertThat(requirement.statusCode()).withFailMessage(requirement.body()).isEqualTo(201);
        String requirementId = data(requirement).get("item").get("id").asText();
        assertThat(data(requirement).get("item").get("status").asText()).isEqualTo("DRAFT");
        var inReview = request(product, "POST", base + "/" + requirementId + "/transition",
                "{\"toStatus\":\"IN_REVIEW\",\"revision\":0}", "application/json", csrf(product));
        assertThat(inReview.statusCode()).withFailMessage(inReview.body()).isEqualTo(200);
        assertThat(request(product, "POST", base + "/" + requirementId + "/transition",
                "{\"toStatus\":\"CONFIRMED\",\"revision\":1}", "application/json", csrf(product)).statusCode()).isEqualTo(200);
        var task = request(product, "POST", base,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "实现预约接口", "description", "提供后端预约接口",
                        "priority", 1, "ownerId", developerId, "reviewerId", productId,
                        "parentId", requirementId)), "application/json", csrf(product));
        assertThat(task.statusCode()).withFailMessage(task.body()).isEqualTo(201);
        String taskId = data(task).get("item").get("id").asText();
        assertThat(data(task).get("parent").get("id").asText()).isEqualTo(requirementId);
        assertThat(data(request(product, "GET", base + "/" + requirementId, null, null, null))
                .get("children").get(0).get("id").asText()).isEqualTo(taskId);
        assertThat(data(request(developer, "GET", "/api/v1/work-items/mine", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(1);
        assertThat(data(request(developer, "GET", "/api/v1/inbox/work-notifications", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(1);
        assertThat(request(developer, "POST", base + "/" + taskId + "/transition",
                "{\"toStatus\":\"IN_PROGRESS\",\"revision\":0}", "application/json", csrf(developer)).statusCode()).isEqualTo(200);
        assertThat(request(developer, "POST", base + "/" + taskId + "/transition",
                "{\"toStatus\":\"IN_ACCEPTANCE\",\"revision\":1}", "application/json", csrf(developer)).statusCode()).isEqualTo(200);
        assertThat(request(product, "POST", base + "/" + taskId + "/transition",
                "{\"toStatus\":\"DONE\",\"revision\":2}", "application/json", csrf(product)).statusCode()).isEqualTo(200);
        var bugFields = new java.util.LinkedHashMap<String, Object>();
        bugFields.put("type", "BUG"); bugFields.put("title", "预约结果重复提交");
        bugFields.put("description", "确认按钮重复点击时写入两次"); bugFields.put("priority", 1);
        bugFields.put("severity", "MAJOR"); bugFields.put("ownerId", developerId);
        bugFields.put("reviewerId", testerId); bugFields.put("parentId", requirementId);
        bugFields.put("environment", "测试环境"); bugFields.put("stepsToReproduce", "连续点击两次确认按钮");
        bugFields.put("expectedResult", "仅保存一次"); bugFields.put("actualResult", "保存两次");
        var bug = request(tester, "POST", base, JSON.writeValueAsString(bugFields), "application/json", csrf(tester));
        assertThat(bug.statusCode()).withFailMessage(bug.body()).isEqualTo(201);
        String bugId = data(bug).get("item").get("id").asText();
        String commentKey = UUID.randomUUID().toString();
        String feedback = JSON.writeValueAsString(Map.of("body", "研发请核对重复提交的复现步骤",
                "requestKey", commentKey, "mentionUserIds", java.util.List.of(developerId)));
        var commented = request(tester, "POST", base + "/" + bugId + "/comments", feedback,
                "application/json", csrf(tester));
        assertThat(commented.statusCode()).withFailMessage(commented.body()).isEqualTo(201);
        assertThat(data(request(tester, "POST", base + "/" + bugId + "/comments", feedback,
                "application/json", csrf(tester))).get("id").asText())
                .isEqualTo(data(commented).get("id").asText());
        assertThat(request(tester, "POST", base + "/" + bugId + "/comments",
                JSON.writeValueAsString(Map.of("body", "不同反馈", "requestKey", commentKey)),
                "application/json", csrf(tester)).statusCode()).isEqualTo(409);
        assertThat(data(request(developer, "GET", "/api/v1/inbox/work-notifications", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(3);
        assertThat(request(tester, "POST", base + "/" + bugId + "/transition",
                "{\"toStatus\":\"TRIAGE\",\"revision\":0}", "application/json", csrf(tester)).statusCode()).isEqualTo(200);
        assertThat(request(developer, "POST", base + "/" + bugId + "/transition",
                "{\"toStatus\":\"FIXING\",\"revision\":1}", "application/json", csrf(developer)).statusCode()).isEqualTo(200);
        assertThat(request(developer, "POST", base + "/" + bugId + "/transition",
                "{\"toStatus\":\"VERIFYING\",\"revision\":2}", "application/json", csrf(developer)).statusCode()).isEqualTo(400);
        var verifying = request(developer, "POST", base + "/" + bugId + "/transition",
                JSON.writeValueAsString(Map.of("toStatus", "VERIFYING", "revision", 2,
                        "fixSummary", "增加幂等校验", "fixVersion", "build-101")), "application/json", csrf(developer));
        assertThat(verifying.statusCode()).withFailMessage(verifying.body()).isEqualTo(200);
        assertThat(request(developer, "POST", base + "/" + bugId + "/transition",
                "{\"toStatus\":\"CLOSED\",\"revision\":3,\"verificationNote\":\"通过\"}",
                "application/json", csrf(developer)).statusCode()).isEqualTo(403);
        var reopened = request(tester, "POST", base + "/" + bugId + "/transition",
                JSON.writeValueAsString(Map.of("toStatus", "REOPENED", "revision", 3, "note", "再次复现",
                        "verificationNote", "连续点击仍写入两次")), "application/json", csrf(tester));
        assertThat(reopened.statusCode()).withFailMessage(reopened.body()).isEqualTo(200);
        assertThat(request(developer, "POST", base + "/" + bugId + "/transition",
                "{\"toStatus\":\"FIXING\",\"revision\":4}", "application/json", csrf(developer)).statusCode()).isEqualTo(200);
        assertThat(request(developer, "POST", base + "/" + bugId + "/transition",
                JSON.writeValueAsString(Map.of("toStatus", "VERIFYING", "revision", 5,
                        "fixSummary", "事务内校验重复请求", "fixVersion", "build-102")),
                "application/json", csrf(developer)).statusCode()).isEqualTo(200);
        var closed = request(tester, "POST", base + "/" + bugId + "/transition",
                JSON.writeValueAsString(Map.of("toStatus", "CLOSED", "revision", 6,
                        "verificationNote", "build-102 回归通过")), "application/json", csrf(tester));
        assertThat(closed.statusCode()).withFailMessage(closed.body()).isEqualTo(200);
        assertThat(data(closed).get("item").get("status").asText()).isEqualTo("CLOSED");
        assertThat(data(closed).get("history").size()).isGreaterThanOrEqualTo(8);
        var repeatedBugFields = new java.util.LinkedHashMap<>(bugFields);
        repeatedBugFields.put("title", "预约结果重复提交的重复报告");
        var repeatedBug = request(tester, "POST", base, JSON.writeValueAsString(repeatedBugFields),
                "application/json", csrf(tester));
        assertThat(repeatedBug.statusCode()).withFailMessage(repeatedBug.body()).isEqualTo(201);
        String repeatedBugId = data(repeatedBug).get("item").get("id").asText();
        String repeatedPath = base + "/" + repeatedBugId + "/transition";
        assertThat(request(tester, "POST", repeatedPath,
                JSON.writeValueAsString(Map.of("toStatus", "WONT_FIX", "revision", 0,
                        "dispositionReason", "与原报告重复")), "application/json", csrf(tester)).statusCode()).isEqualTo(400);
        assertThat(request(tester, "POST", repeatedPath,
                JSON.writeValueAsString(Map.of("toStatus", "WONT_FIX", "revision", 0,
                        "dispositionType", "DUPLICATE", "dispositionReason", "与原报告重复")),
                "application/json", csrf(tester)).statusCode()).isEqualTo(400);
        var disposed = request(tester, "POST", repeatedPath,
                JSON.writeValueAsString(Map.of("toStatus", "WONT_FIX", "revision", 0,
                        "dispositionType", "DUPLICATE", "dispositionReason", "与原报告重复",
                        "duplicateOf", bugId)), "application/json", csrf(tester));
        assertThat(disposed.statusCode()).withFailMessage(disposed.body()).isEqualTo(200);
        assertThat(data(disposed).get("item").get("duplicateOf").asText()).isEqualTo(bugId);
        assertThat(data(disposed).get("item").get("dispositionType").asText()).isEqualTo("DUPLICATE");
        assertThat(request(manager, "DELETE", "/api/v1/projects/" + project + "/members/" + developerId,
                null, null, csrf(manager)).statusCode()).isEqualTo(204);
        assertThat(request(developer, "GET", base + "/" + bugId, null, null, null).statusCode()).isEqualTo(404);
        assertThat(data(request(developer, "GET", "/api/v1/inbox/work-notifications", null, null, null))
                .get("total").asInt()).isZero();
    }
    @Test void developerCanInitiateAndAssignTasksAndBugsWithinTheirProject() throws Exception {
        var manager = login("platform");
        String project = createProject(manager).get("id").asText();
        String initiatorId = account("dev" + UUID.randomUUID().toString().substring(0, 8), false);
        String assigneeId = account("dev" + UUID.randomUUID().toString().substring(0, 8), false);
        String testerId = account("test" + UUID.randomUUID().toString().substring(0, 8), false);
        for (var entry : Map.of(initiatorId, "DEVELOPMENT", assigneeId, "DEVELOPMENT", testerId, "TEST").entrySet()) {
            var added = request(manager, "POST", "/api/v1/projects/" + project + "/members",
                    JSON.writeValueAsString(Map.of("userId", entry.getKey(), "roles", java.util.List.of(entry.getValue()))),
                    "application/json", csrf(manager));
            assertThat(added.statusCode()).withFailMessage(added.body()).isEqualTo(201);
        }
        var initiator = login(accounts.selectById(initiatorId).getUsername());
        var assignee = login(accounts.selectById(assigneeId).getUsername());
        String base = "/api/v1/projects/" + project + "/work-items";
        var eligible = request(initiator, "GET", base + "/eligible-members", null, null, null);
        assertThat(eligible.statusCode()).isEqualTo(200);
        assertThat(eligible.body()).contains(assigneeId, testerId);
        var task = request(initiator, "POST", base,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "实现接口限流",
                        "description", "补充接口请求限流逻辑", "priority", 2,
                        "ownerId", assigneeId, "reviewerId", testerId,
                        "collaboratorIds", java.util.List.of(initiatorId))), "application/json", csrf(initiator));
        assertThat(task.statusCode()).withFailMessage(task.body()).isEqualTo(201);
        assertThat(data(task).get("item").get("reporterId").asText()).isEqualTo(initiatorId);
        assertThat(data(task).get("item").get("ownerId").asText()).isEqualTo(assigneeId);
        assertThat(data(task).get("item").get("reviewerId").asText()).isEqualTo(testerId);
        assertThat(data(request(assignee, "GET", "/api/v1/work-items/mine", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(1);
        assertThat(data(request(assignee, "GET", "/api/v1/inbox/work-notifications", null, null, null))
                .get("total").asInt()).isGreaterThanOrEqualTo(1);
        var bugFields = new java.util.LinkedHashMap<String, Object>();
        bugFields.put("type", "BUG"); bugFields.put("title", "接口重复响应");
        bugFields.put("description", "高并发请求返回重复记录"); bugFields.put("priority", 2);
        bugFields.put("severity", "MAJOR"); bugFields.put("ownerId", assigneeId);
        bugFields.put("reviewerId", testerId); bugFields.put("environment", "开发环境");
        bugFields.put("stepsToReproduce", "连续提交两次请求");
        bugFields.put("expectedResult", "只返回一条记录"); bugFields.put("actualResult", "返回两条记录");
        var bug = request(initiator, "POST", base, JSON.writeValueAsString(bugFields),
                "application/json", csrf(initiator));
        assertThat(bug.statusCode()).withFailMessage(bug.body()).isEqualTo(201);
        assertThat(data(bug).get("item").get("ownerId").asText()).isEqualTo(assigneeId);
        assertThat(data(bug).get("item").get("reviewerId").asText()).isEqualTo(testerId);
        var requirement = request(initiator, "POST", base,
                JSON.writeValueAsString(Map.of("type", "REQUIREMENT", "title", "研发提出需求",
                        "description", "仅用于验证角色边界", "acceptanceCriteria", "已检查权限", "priority", 2)),
                "application/json", csrf(initiator));
        assertThat(requirement.statusCode()).isEqualTo(403);
        var outsider = login("member");
        assertThat(request(outsider, "GET", base + "/eligible-members", null, null, null).statusCode()).isEqualTo(404);
    }
    @Test void everyBusinessRoleCanAssignAndLaterReassignItsOwnReportedTask() throws Exception {
        var manager = login("platform");
        String project = createProject(manager).get("id").asText();
        String base = "/api/v1/projects/" + project + "/work-items";
        for (String role : java.util.List.of("PRODUCT", "DESIGN", "DEVELOPMENT", "TEST", "MANAGER")) {
            String reporterId = account("assign" + UUID.randomUUID().toString().substring(0, 8), false);
            var added = request(manager, "POST", "/api/v1/projects/" + project + "/members",
                    JSON.writeValueAsString(Map.of("userId", reporterId, "roles", java.util.List.of(role))),
                    "application/json", csrf(manager));
            assertThat(added.statusCode()).as(role).isEqualTo(201);
            var reporter = login(accounts.selectById(reporterId).getUsername());
            var created = request(reporter, "POST", base,
                    JSON.writeValueAsString(Map.of("type", "TASK", "title", role + " 指派任务",
                            "description", "交给项目经理", "priority", 2,
                            "ownerId", adminId, "reviewerId", adminId)),
                    "application/json", csrf(reporter));
            assertThat(created.statusCode()).as(role).withFailMessage(created.body()).isEqualTo(201);
            String itemId = data(created).get("item").get("id").asText();
            assertThat(data(created).get("item").get("ownerId").asText()).isEqualTo(adminId);
            var reassigned = request(reporter, "PUT", base + "/" + itemId,
                    JSON.writeValueAsString(Map.of("type", "TASK", "title", role + " 指派任务",
                            "description", "由发起人继续处理", "priority", 2,
                            "ownerId", reporterId, "reviewerId", adminId, "revision", 0)),
                    "application/json", csrf(reporter));
            assertThat(reassigned.statusCode()).as(role).withFailMessage(reassigned.body()).isEqualTo(200);
            assertThat(data(reassigned).get("item").get("ownerId").asText()).isEqualTo(reporterId);
        }
    }
    @Test void richWorkCreationAndEditingSaveImagesAtomically() throws Exception {
        var manager = login("platform");
        String project = createProject(manager).get("id").asText();
        String reporterId = account("rich" + UUID.randomUUID().toString().substring(0, 8), false);
        String assigneeId = account("rich" + UUID.randomUUID().toString().substring(0, 8), false);
        for (String id : java.util.List.of(reporterId, assigneeId)) {
            var added = request(manager, "POST", "/api/v1/projects/" + project + "/members",
                    JSON.writeValueAsString(Map.of("userId", id, "roles", java.util.List.of("DEVELOPMENT"))),
                    "application/json", csrf(manager));
            assertThat(added.statusCode()).isEqualTo(201);
        }
        var reporter = login(accounts.selectById(reporterId).getUsername());
        var assignee = login(accounts.selectById(assigneeId).getUsername());
        var image = new ByteArrayOutputStream();
        assertThat(ImageIO.write(new BufferedImage(2, 2, BufferedImage.TYPE_INT_RGB), "png", image)).isTrue();
        String base = "/api/v1/projects/" + project + "/work-items";
        String firstToken = UUID.randomUUID().toString();
        String description = "请核对公式 $E=mc^2$ 与截图 ![证据](teamsync-pending:" + firstToken + ")";
        String createPayload = JSON.writeValueAsString(Map.of(
                "item", Map.of("type", "TASK", "title", "图文任务", "description", description,
                        "priority", 2, "ownerId", assigneeId),
                "files", java.util.List.of(Map.of("id", firstToken, "inline", true))));
        var created = multipart(reporter, "POST", base + "/with-attachments", createPayload,
                "pasted.png", "image/png", image.toByteArray());
        assertThat(created.statusCode()).withFailMessage(created.body()).isEqualTo(201);
        var first = data(created);
        String itemId = first.get("item").get("id").asText();
        String attachmentId = first.get("attachments").get(0).get("id").asText();
        assertThat(first.get("item").get("ownerId").asText()).isEqualTo(assigneeId);
        assertThat(first.get("item").get("description").asText())
                .contains("/attachments/" + attachmentId + "/preview").doesNotContain("teamsync-pending:");
        assertThat(request(assignee, "GET", base + "/" + itemId + "/attachments/" + attachmentId + "/preview",
                null, null, null).statusCode()).isEqualTo(200);

        String nextToken = UUID.randomUUID().toString();
        String updatePayload = JSON.writeValueAsString(Map.of(
                "item", Map.of("type", "TASK", "title", "图文任务", "description",
                        "新增截图 ![第二张](teamsync-pending:" + nextToken + ")", "priority", 2,
                        "ownerId", assigneeId, "revision", first.get("item").get("revision").asLong()),
                "files", java.util.List.of(Map.of("id", nextToken, "inline", true))));
        var updated = multipart(assignee, "PUT", base + "/" + itemId + "/with-attachments",
                updatePayload, "second.png", "image/png", image.toByteArray());
        assertThat(updated.statusCode()).withFailMessage(updated.body()).isEqualTo(200);
        assertThat(data(updated).get("attachments").size()).isEqualTo(2);
        assertThat(data(updated).get("item").get("description").asText()).contains("/preview");

        String logToken = UUID.randomUUID().toString();
        String filePayload = JSON.writeValueAsString(Map.of(
                "item", Map.of("type", "TASK", "title", "图文任务",
                        "description", data(updated).get("item").get("description").asText(),
                        "priority", 2, "ownerId", assigneeId,
                        "revision", data(updated).get("item").get("revision").asLong()),
                "files", java.util.List.of(Map.of("id", logToken, "inline", false))));
        var withFile = multipart(assignee, "PUT", base + "/" + itemId + "/with-attachments",
                filePayload, "proof.log", "text/plain", "Expected output recorded".getBytes(StandardCharsets.UTF_8));
        assertThat(withFile.statusCode()).withFailMessage(withFile.body()).isEqualTo(200);
        assertThat(data(withFile).get("attachments").size()).isEqualTo(3);

        long before = jdbc.queryForObject("SELECT COUNT(*) FROM ts_work_item WHERE project_id=?", Long.class, project);
        long storedBefore;
        try (var paths = Files.list(TEST_FILES)) { storedBefore = paths.count(); }
        String badToken = UUID.randomUUID().toString();
        String badPayload = JSON.writeValueAsString(Map.of(
                "item", Map.of("type", "TASK", "title", "无效图片", "description",
                        "![错误](teamsync-pending:" + badToken + ")", "priority", 2),
                "files", java.util.List.of(Map.of("id", badToken, "inline", true))));
        var rejected = multipart(reporter, "POST", base + "/with-attachments", badPayload,
                "not-image.log", "text/plain", "not an image".getBytes(StandardCharsets.UTF_8));
        assertThat(rejected.statusCode()).isEqualTo(400);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM ts_work_item WHERE project_id=?", Long.class, project))
                .isEqualTo(before);
        try (var paths = Files.list(TEST_FILES)) { assertThat(paths.count()).isEqualTo(storedBefore); }
    }
    @Test void workItemsPinDocumentVersionsRejectDependencyCyclesAndProtectEvidence() throws Exception {
        var manager = login("platform");
        String project = createProject(manager).get("id").asText();
        assertThat(request(manager, "POST", "/api/v1/projects/" + project + "/members",
                JSON.writeValueAsString(Map.of("userId", memberId, "roles", java.util.List.of("DEVELOPMENT"))),
                "application/json", csrf(manager)).statusCode()).isEqualTo(201);
        var member = login("member");
        var outsider = login("otheradmin");
        String docBase = "/api/v1/projects/" + project + "/documents";
        var document = request(manager, "POST", docBase,
                JSON.writeValueAsString(Map.of("type", "MARKDOWN", "title", "接口契约", "body", "# v1")),
                "application/json", csrf(manager));
        assertThat(document.statusCode()).isEqualTo(201);
        String documentId = data(document).get("document").get("id").asText();
        String docPath = docBase + "/" + documentId;
        var v1 = request(manager, "POST", docPath + "/publish",
                "{\"revision\":0,\"versionLabel\":\"v1\",\"changeSummary\":\"初版\"}",
                "application/json", csrf(manager));
        assertThat(v1.statusCode()).withFailMessage(v1.body()).isEqualTo(200);
        String v1Id = data(v1).get("id").asText();
        String workBase = "/api/v1/projects/" + project + "/work-items";
        var first = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "实现接口", "description", "按固定契约开发",
                        "priority", 1, "ownerId", memberId)), "application/json", csrf(manager));
        var second = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "联调接口", "description", "接口完成后联调",
                        "priority", 2, "ownerId", memberId)), "application/json", csrf(manager));
        assertThat(first.statusCode()).withFailMessage(first.body()).isEqualTo(201);
        assertThat(second.statusCode()).withFailMessage(second.body()).isEqualTo(201);
        String firstId = data(first).get("item").get("id").asText();
        String secondId = data(second).get("item").get("id").asText();
        var linked = request(manager, "POST", workBase + "/" + firstId + "/document-links",
                JSON.writeValueAsString(Map.of("documentId", documentId, "versionId", v1Id)),
                "application/json", csrf(manager));
        assertThat(linked.statusCode()).withFailMessage(linked.body()).isEqualTo(200);
        var draft = request(manager, "PUT", docPath + "/draft",
                JSON.writeValueAsString(Map.of("revision", 1, "title", "接口契约", "body", "# v2")),
                "application/json", csrf(manager));
        assertThat(draft.statusCode()).isEqualTo(200);
        assertThat(request(manager, "POST", docPath + "/publish",
                "{\"revision\":2,\"versionLabel\":\"v2\",\"changeSummary\":\"更新字段\"}",
                "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        var pinned = data(request(member, "GET", workBase + "/" + firstId, null, null, null))
                .get("documents").get(0);
        assertThat(pinned.get("versionId").asText()).isEqualTo(v1Id);
        assertThat(pinned.get("newerAvailable").asBoolean()).isTrue();
        assertThat(request(manager, "POST", workBase + "/" + secondId + "/dependencies",
                JSON.writeValueAsString(Map.of("predecessorId", firstId)), "application/json", csrf(manager))
                .statusCode()).isEqualTo(200);
        assertThat(request(manager, "POST", workBase + "/" + firstId + "/dependencies",
                JSON.writeValueAsString(Map.of("predecessorId", secondId)), "application/json", csrf(manager))
                .statusCode()).isEqualTo(409);
        String boundary = "work" + UUID.randomUUID().toString().replace("-", "");
        String fileBody = "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"repro.log\"\r\n"
                + "Content-Type: text/plain\r\n\r\nRepeated submission observed\n\r\n--" + boundary + "--\r\n";
        var evidence = request(member, "POST", workBase + "/" + secondId + "/attachments?revision=0",
                fileBody, "multipart/form-data; boundary=" + boundary, csrf(member));
        assertThat(evidence.statusCode()).withFailMessage(evidence.body()).isEqualTo(201);
        String evidenceId = data(evidence).get("id").asText();
        String download = workBase + "/" + secondId + "/attachments/" + evidenceId + "/download";
        assertThat(request(member, "GET", download, null, null, null).body()).contains("Repeated submission observed");
        assertThat(request(member, "GET", workBase + "/" + secondId + "/attachments/" + evidenceId + "/preview",
                null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(outsider, "GET", download, null, null, null).statusCode()).isEqualTo(404);
        assertThat(request(manager, "DELETE", "/api/v1/projects/" + project + "/members/" + memberId,
                null, null, csrf(manager)).statusCode()).isEqualTo(409);
    }
    @Test void schedulesPublishVersionsDetectCrossProjectOverloadAndHideOtherProjectDetails() throws Exception {
        var admin = login("platform");
        String firstProject = createProject(admin).get("id").asText();
        String secondProject = createProject(admin).get("id").asText();
        String managerId = account("plan" + UUID.randomUUID().toString().substring(0, 8), false);
        for (String project : java.util.List.of(firstProject, secondProject)) {
            assertThat(request(admin, "POST", "/api/v1/projects/" + project + "/members",
                    JSON.writeValueAsString(Map.of("userId", memberId, "roles", java.util.List.of("DEVELOPMENT"))),
                    "application/json", csrf(admin)).statusCode()).isEqualTo(201);
        }
        assertThat(request(admin, "POST", "/api/v1/projects/" + firstProject + "/members",
                JSON.writeValueAsString(Map.of("userId", managerId, "roles", java.util.List.of("MANAGER"))),
                "application/json", csrf(admin)).statusCode()).isEqualTo(201);
        var otherManager = login(accounts.selectById(managerId).getUsername());
        var developer = login("member");
        LocalDate monday = LocalDate.now().plusWeeks(1).with(DayOfWeek.MONDAY);
        String firstBase = "/api/v1/projects/" + firstProject;
        String secondBase = "/api/v1/projects/" + secondProject;
        var firstTask = request(admin, "POST", firstBase + "/work-items",
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "第一项目开发任务",
                        "description", "排期开发", "priority", 2, "ownerId", memberId,
                        "estimatedHours", 6, "targetDate", monday.plusDays(4).toString())),
                "application/json", csrf(admin));
        var secondTask = request(admin, "POST", secondBase + "/work-items",
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "保密项目开发任务",
                        "description", "另一项目排期", "priority", 2, "ownerId", memberId)),
                "application/json", csrf(admin));
        assertThat(firstTask.statusCode()).withFailMessage(firstTask.body()).isEqualTo(201);
        assertThat(secondTask.statusCode()).withFailMessage(secondTask.body()).isEqualTo(201);
        String firstId = data(firstTask).get("item").get("id").asText();
        String secondId = data(secondTask).get("item").get("id").asText();
        String firstSchedule = firstBase + "/schedule";
        String secondSchedule = secondBase + "/schedule";
        assertThat(data(request(admin, "GET", firstSchedule + "?weekStart=" + monday, null, null, null))
                .get("draftRevision").asLong()).isZero();
        assertThat(request(developer, "PUT", firstSchedule + "/draft",
                JSON.writeValueAsString(Map.of("revision", 0, "itemId", firstId,
                        "userId", memberId, "workDate", monday.toString(), "hours", 4)),
                "application/json", csrf(developer)).statusCode()).isEqualTo(403);
        var firstDraft = request(admin, "PUT", firstSchedule + "/draft",
                JSON.writeValueAsString(Map.of("revision", 0, "itemId", firstId,
                        "userId", memberId, "workDate", monday.toString(), "hours", 4)),
                "application/json", csrf(admin));
        assertThat(firstDraft.statusCode()).withFailMessage(firstDraft.body()).isEqualTo(200);
        assertThat(data(request(developer, "GET", firstSchedule + "?weekStart=" + monday, null, null, null))
                .get("published").size()).isZero();
        assertThat(data(request(developer, "GET", firstSchedule + "?weekStart=" + monday, null, null, null))
                .get("draft").size()).isZero();
        long unreadBefore = data(request(developer, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("unreadScheduleNotifications").asLong();
        var firstPublish = request(admin, "POST", firstSchedule + "/publish",
                JSON.writeValueAsString(Map.of("revision", 1, "reason", "首次计划")),
                "application/json", csrf(admin));
        assertThat(firstPublish.statusCode()).withFailMessage(firstPublish.body()).isEqualTo(200);
        assertThat(data(firstPublish).get("version").asInt()).isEqualTo(1);
        assertThat(data(request(developer, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("unreadScheduleNotifications").asLong()).isEqualTo(unreadBefore + 1);
        var planNotices = data(request(developer, "GET", "/api/v1/inbox/schedule-notifications",
                null, null, null));
        assertThat(planNotices.get("items").get(0).get("projectId").asText()).isEqualTo(firstProject);
        String noticeId = planNotices.get("items").get(0).get("id").asText();
        assertThat(request(developer, "POST", "/api/v1/inbox/schedule-notifications/" + noticeId + "/read",
                null, "application/json", csrf(developer)).statusCode()).isEqualTo(204);
        assertThat(data(request(developer, "GET", "/api/v1/inbox/counts", null, null, null))
                .get("unreadScheduleNotifications").asLong()).isEqualTo(unreadBefore);
        assertThat(data(request(developer, "GET", firstSchedule + "?weekStart=" + monday, null, null, null))
                .get("published").size()).isEqualTo(1);
        assertThat(request(developer, "GET", firstSchedule + "/capacity?weekStart=" + monday,
                null, null, null).statusCode()).isEqualTo(403);
        assertThat(request(admin, "PUT", secondSchedule + "/draft",
                JSON.writeValueAsString(Map.of("revision", 0, "itemId", secondId,
                        "userId", memberId, "workDate", monday.toString(), "hours", 5)),
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(request(admin, "POST", secondSchedule + "/publish",
                JSON.writeValueAsString(Map.of("revision", 1, "reason", "首次计划")),
                "application/json", csrf(admin)).statusCode()).isEqualTo(409);
        var secondPublish = request(admin, "POST", secondSchedule + "/publish",
                JSON.writeValueAsString(Map.of("revision", 1, "reason", "首次计划",
                        "conflictReason", "两个项目同日交付，经理确认保留冲突")),
                "application/json", csrf(admin));
        assertThat(secondPublish.statusCode()).withFailMessage(secondPublish.body()).isEqualTo(200);
        assertThat(data(secondPublish).get("conflicts").get(0).get("code").asText()).isEqualTo("OVER_CAPACITY");
        assertThat(request(otherManager, "GET", secondSchedule + "?weekStart=" + monday,
                null, null, null).statusCode()).isEqualTo(404);
        var capacityResponse = request(otherManager, "GET", firstSchedule + "/capacity?weekStart=" + monday,
                null, null, null);
        assertThat(capacityResponse.statusCode()).withFailMessage(capacityResponse.body()).isEqualTo(200);
        assertThat(capacityResponse.body()).doesNotContain("保密项目开发任务", secondId);
        JsonNode mondayCapacity = null;
        for (JsonNode day : data(capacityResponse))
            if (day.get("userId").asText().equals(memberId) && day.get("workDate").asText().equals(monday.toString()))
                mondayCapacity = day;
        assertThat(mondayCapacity).isNotNull();
        assertThat(mondayCapacity.get("totalHours").asDouble()).isEqualTo(9);
        assertThat(mondayCapacity.get("visibleProjectHours").asDouble()).isEqualTo(4);
        assertThat(mondayCapacity.get("otherHours").asDouble()).isEqualTo(5);
        assertThat(mondayCapacity.get("overloaded").asBoolean()).isTrue();
        var leave = request(otherManager, "PUT", firstSchedule + "/capacity/" + memberId + "/" + monday,
                JSON.writeValueAsString(Map.of("leaveHours", 2, "reservedHours", 0)),
                "application/json", csrf(otherManager));
        assertThat(leave.statusCode()).withFailMessage(leave.body()).isEqualTo(200);
        assertThat(data(leave).get("availableHours").asDouble()).isEqualTo(6);
        assertThat(request(admin, "PUT", firstSchedule + "/draft",
                JSON.writeValueAsString(Map.of("revision", 1, "itemId", firstId,
                        "userId", memberId, "workDate", monday.toString(), "hours", 1)),
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(request(admin, "POST", firstSchedule + "/publish",
                JSON.writeValueAsString(Map.of("revision", 2)), "application/json", csrf(admin)).statusCode()).isEqualTo(400);
        var revised = request(admin, "POST", firstSchedule + "/publish",
                JSON.writeValueAsString(Map.of("revision", 2, "reason", "调整投入，解决跨项目超载")),
                "application/json", csrf(admin));
        assertThat(revised.statusCode()).withFailMessage(revised.body()).isEqualTo(200);
        assertThat(data(revised).get("version").asInt()).isEqualTo(2);
        assertThat(jdbc.queryForObject("SELECT hours FROM ts_schedule_allocation WHERE project_id=? AND version_no=1 AND item_id=?",
                java.math.BigDecimal.class, firstProject, firstId)).isEqualByComparingTo("4");
    }
    @Test void schedulesRejectParentTaskAndRequireReasonForDependencyDateConflict() throws Exception {
        var manager = login("platform");
        String project = createProject(manager).get("id").asText();
        assertThat(request(manager, "POST", "/api/v1/projects/" + project + "/members",
                JSON.writeValueAsString(Map.of("userId", memberId, "roles", java.util.List.of("DEVELOPMENT"))),
                "application/json", csrf(manager)).statusCode()).isEqualTo(201);
        String workBase = "/api/v1/projects/" + project + "/work-items";
        String schedule = "/api/v1/projects/" + project + "/schedule";
        LocalDate monday = LocalDate.now().plusWeeks(2).with(DayOfWeek.MONDAY);
        var parent = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "父任务", "description", "由子任务交付",
                        "priority", 2, "ownerId", memberId)), "application/json", csrf(manager));
        assertThat(parent.statusCode()).isEqualTo(201);
        String parentId = data(parent).get("item").get("id").asText();
        var child = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "具体子任务", "description", "实际执行",
                        "priority", 2, "ownerId", memberId, "parentId", parentId)),
                "application/json", csrf(manager));
        assertThat(child.statusCode()).isEqualTo(201);
        String childId = data(child).get("item").get("id").asText();
        var successor = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "依赖子任务", "description", "等待前置完成",
                        "priority", 2, "ownerId", memberId)), "application/json", csrf(manager));
        assertThat(successor.statusCode()).isEqualTo(201);
        String successorId = data(successor).get("item").get("id").asText();
        assertThat(request(manager, "POST", workBase + "/" + successorId + "/dependencies",
                JSON.writeValueAsString(Map.of("predecessorId", childId)),
                "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        assertThat(request(manager, "PUT", schedule + "/draft",
                JSON.writeValueAsString(Map.of("revision", 0, "itemId", parentId, "userId", memberId,
                        "workDate", monday.toString(), "hours", 1)),
                "application/json", csrf(manager)).statusCode()).isEqualTo(400);
        assertThat(request(manager, "PUT", schedule + "/draft",
                JSON.writeValueAsString(Map.of("revision", 0, "itemId", childId, "userId", memberId,
                        "workDate", monday.plusDays(2).toString(), "hours", 1)),
                "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        assertThat(request(manager, "PUT", schedule + "/draft",
                JSON.writeValueAsString(Map.of("revision", 1, "itemId", successorId, "userId", memberId,
                        "workDate", monday.toString(), "hours", 1)),
                "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        assertThat(request(manager, "POST", schedule + "/publish",
                JSON.writeValueAsString(Map.of("revision", 2, "reason", "初版")),
                "application/json", csrf(manager)).statusCode()).isEqualTo(409);
        var published = request(manager, "POST", schedule + "/publish",
                JSON.writeValueAsString(Map.of("revision", 2, "reason", "初版",
                        "conflictReason", "前置工作尚在进行，经理确认先准备后续任务")),
                "application/json", csrf(manager));
        assertThat(published.statusCode()).withFailMessage(published.body()).isEqualTo(200);
        assertThat(data(published).get("conflicts").get(0).get("code").asText()).isEqualTo("DEPENDENCY_DATE");
        assertThat(request(login("otheradmin"), "GET", schedule + "?weekStart=" + monday,
                null, null, null).statusCode()).isEqualTo(404);
    }
    @Test void boardsRespectScopeAndKeepProjectPrioritySeparateFromTaskFlow() throws Exception {
        var manager = login("platform");
        String project = createProject(manager).get("id").asText();
        assertThat(request(manager, "POST", "/api/v1/projects/" + project + "/members",
                JSON.writeValueAsString(Map.of("userId", memberId, "roles", java.util.List.of("DEVELOPMENT"))),
                "application/json", csrf(manager)).statusCode()).isEqualTo(201);
        var developer = login("member");
        String workBase = "/api/v1/projects/" + project + "/work-items";
        var parent = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "父任务", "description", "拆分后汇总",
                        "priority", 2, "ownerId", memberId)), "application/json", csrf(manager));
        assertThat(parent.statusCode()).isEqualTo(201);
        String parentId = data(parent).get("item").get("id").asText();
        var child = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "已完成子任务", "description", "已验收",
                        "priority", 2, "ownerId", memberId, "parentId", parentId)),
                "application/json", csrf(manager));
        assertThat(child.statusCode()).isEqualTo(201);
        String childId = data(child).get("item").get("id").asText();
        assertThat(request(manager, "POST", workBase + "/" + childId + "/transition",
                "{\"toStatus\":\"IN_PROGRESS\",\"revision\":0}", "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        assertThat(request(manager, "POST", workBase + "/" + childId + "/transition",
                "{\"toStatus\":\"IN_ACCEPTANCE\",\"revision\":1}", "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        assertThat(request(manager, "POST", workBase + "/" + childId + "/transition",
                "{\"toStatus\":\"DONE\",\"revision\":2}", "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        var overdue = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "待处理且逾期任务",
                        "description", "需要推进", "priority", 1, "ownerId", memberId,
                        "targetVersion", "v2", "targetDate", LocalDate.now().minusDays(1).toString())),
                "application/json", csrf(manager));
        assertThat(overdue.statusCode()).withFailMessage(overdue.body()).isEqualTo(201);
        String overdueId = data(overdue).get("item").get("id").asText();
        var bugFields = new java.util.LinkedHashMap<String, Object>();
        bugFields.put("type", "BUG"); bugFields.put("title", "公开缺陷"); bugFields.put("priority", 1);
        bugFields.put("severity", "MAJOR"); bugFields.put("ownerId", memberId);
        bugFields.put("reviewerId", adminId); bugFields.put("environment", "测试环境");
        bugFields.put("stepsToReproduce", "打开页面"); bugFields.put("expectedResult", "成功");
        bugFields.put("actualResult", "失败");
        var bug = request(manager, "POST", workBase, JSON.writeValueAsString(bugFields),
                "application/json", csrf(manager));
        assertThat(bug.statusCode()).withFailMessage(bug.body()).isEqualTo(201);
        String bugId = data(bug).get("item").get("id").asText();
        assertThat(request(manager, "PUT", workBase + "/" + bugId + "/blocked",
                JSON.writeValueAsString(Map.of("blocked", true, "reason", "等待环境恢复", "revision", 0)),
                "application/json", csrf(manager)).statusCode()).isEqualTo(200);
        var restricted = request(manager, "POST", "/api/v1/projects/" + project + "/subsystems",
                JSON.writeValueAsString(Map.of("name", "受限模块", "ownerId", adminId,
                        "restricted", true, "memberIds", java.util.List.of(adminId))),
                "application/json", csrf(manager));
        assertThat(restricted.statusCode()).withFailMessage(restricted.body()).isEqualTo(201);
        String subsystem = data(restricted).get("subsystem").get("id").asText();
        var hiddenTask = request(manager, "POST", workBase,
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "仅授权成员可见任务",
                        "description", "范围隔离", "priority", 1, "ownerId", adminId,
                        "subsystemId", subsystem)), "application/json", csrf(manager));
        assertThat(hiddenTask.statusCode()).withFailMessage(hiddenTask.body()).isEqualTo(201);
        var portfolio = data(request(developer, "GET", "/api/v1/boards/projects?page=1&size=100",
                null, null, null)).get("items");
        JsonNode memberProjectCard = null;
        for (JsonNode card : portfolio) if (card.get("project").get("id").asText().equals(project)) memberProjectCard = card;
        assertThat(memberProjectCard).isNotNull();
        assertThat(memberProjectCard.get("effectiveLeafTasks").asInt()).isEqualTo(2);
        assertThat(memberProjectCard.get("completedLeafTasks").asInt()).isEqualTo(1);
        assertThat(memberProjectCard.get("openBugs").asInt()).isEqualTo(1);
        assertThat(memberProjectCard.get("blockedItems").asInt()).isEqualTo(1);
        assertThat(memberProjectCard.get("overdueItems").asInt()).isEqualTo(1);
        String boardPath = "/api/v1/boards/projects/" + project + "/work-items";
        var board = request(developer, "GET", boardPath, null, null, null);
        assertThat(board.statusCode()).isEqualTo(200);
        assertThat(board.body()).doesNotContain("仅授权成员可见任务", data(hiddenTask).get("item").get("id").asText());
        var filtered = data(request(developer, "GET", boardPath + "?type=TASK&targetVersion=v2",
                null, null, null));
        assertThat(filtered.get("backlog").size()).isEqualTo(1);
        assertThat(filtered.get("backlog").get(0).get("id").asText()).isEqualTo(overdueId);
        assertThat(filtered.get("backlog").get(0).get("allowedTransitions").get(0).asText()).isEqualTo("IN_PROGRESS");
        assertThat(request(developer, "POST", workBase + "/" + overdueId + "/transition",
                "{\"toStatus\":\"IN_PROGRESS\",\"revision\":0}", "application/json", csrf(developer))
                .statusCode()).isEqualTo(200);
        assertThat(data(request(developer, "GET", boardPath + "?type=TASK&targetVersion=v2",
                null, null, null)).get("inProgress").size()).isEqualTo(1);
        var update = request(manager, "PUT", "/api/v1/projects/" + project,
                JSON.writeValueAsString(Map.of("name", "集成测试项目", "description", "", "priority", 0,
                        "status", "PLANNING", "ownerId", adminId, "targetDate", LocalDate.now().plusDays(30).toString(),
                        "revision", 0)), "application/json", csrf(manager));
        assertThat(update.statusCode()).withFailMessage(update.body()).isEqualTo(200);
        assertThat(data(update).get("project").get("priority").asInt()).isZero();
        assertThat(data(update).get("project").get("targetDate").asText()).isEqualTo(LocalDate.now().plusDays(30).toString());
        assertThat(request(login("otheradmin"), "GET", boardPath, null, null, null).statusCode()).isEqualTo(404);
    }
    @Test void fiveBusinessRolesRespectModulePermissionsAndRestrictedScheduleScope() throws Exception {
        var admin = login("platform");
        String project = createProject(admin).get("id").asText();
        String base = "/api/v1/projects/" + project;
        var clients = new java.util.LinkedHashMap<String, HttpClient>();
        for (String role : java.util.List.of("PRODUCT", "DESIGN", "DEVELOPMENT", "TEST", "MANAGER")) {
            String user = account("matrix" + UUID.randomUUID().toString().substring(0, 8), false);
            assertThat(request(admin, "POST", base + "/members",
                    JSON.writeValueAsString(Map.of("userId", user, "roles", java.util.List.of(role))),
                    "application/json", csrf(admin)).statusCode()).isEqualTo(201);
            clients.put(role, login(accounts.selectById(user).getUsername()));
        }
        var document = request(admin, "POST", base + "/documents",
                JSON.writeValueAsString(Map.of("type", "MARKDOWN", "title", "角色验收公共资料", "body", "# public")),
                "application/json", csrf(admin));
        assertThat(document.statusCode()).isEqualTo(201);
        String docId = data(document).get("document").get("id").asText();
        assertThat(request(admin, "POST", base + "/documents/" + docId + "/publish",
                "{\"revision\":0,\"versionLabel\":\"v1\",\"changeSummary\":\"初版\"}",
                "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        var publicTask = request(admin, "POST", base + "/work-items",
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "公共任务", "description", "公开可读", "priority", 2)),
                "application/json", csrf(admin));
        assertThat(publicTask.statusCode()).isEqualTo(201);
        String publicId = data(publicTask).get("item").get("id").asText();
        var subsystem = request(admin, "POST", base + "/subsystems",
                JSON.writeValueAsString(Map.of("name", "私有范围", "restricted", true,
                        "ownerId", adminId, "memberIds", java.util.List.of(adminId))),
                "application/json", csrf(admin));
        String subId = data(subsystem).get("subsystem").get("id").asText();
        var hiddenTask = request(admin, "POST", base + "/work-items",
                JSON.writeValueAsString(Map.of("type", "TASK", "title", "SENSITIVE-MATRIX-WORK", "description", "私有任务",
                        "subsystemId", subId, "priority", 2)), "application/json", csrf(admin));
        assertThat(hiddenTask.statusCode()).isEqualTo(201);
        String hiddenId = data(hiddenTask).get("item").get("id").asText();
        String week = LocalDate.now().plusWeeks(4).with(DayOfWeek.MONDAY).toString();
        assertThat(request(admin, "PUT", base + "/schedule/draft",
                JSON.writeValueAsString(Map.of("revision", 0, "itemId", hiddenId, "userId", adminId,
                        "workDate", week, "hours", 1)), "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        assertThat(request(admin, "POST", base + "/schedule/publish",
                "{\"revision\":1,\"reason\":\"scope-matrix\"}", "application/json", csrf(admin)).statusCode()).isEqualTo(200);
        for (var entry : clients.entrySet()) {
            String role = entry.getKey();
            HttpClient actor = entry.getValue();
            assertThat(request(actor, "GET", "/api/v1/users", null, null, null).statusCode()).as(role).isEqualTo(403);
            assertThat(request(actor, "GET", base + "/documents/" + docId, null, null, null).statusCode()).as(role).isEqualTo(200);
            assertThat(request(actor, "GET", base + "/work-items/" + publicId, null, null, null).statusCode()).as(role).isEqualTo(200);
            assertThat(request(actor, "GET", base + "/work-items/" + hiddenId, null, null, null).statusCode()).as(role).isEqualTo(404);
            var board = request(actor, "GET", "/api/v1/boards/projects/" + project + "/work-items", null, null, null);
            assertThat(board.statusCode()).isEqualTo(200);
            assertThat(board.body()).as(role).doesNotContain("SENSITIVE-MATRIX-WORK", hiddenId);
            var schedule = request(actor, "GET", base + "/schedule?weekStart=" + week, null, null, null);
            assertThat(schedule.statusCode()).isEqualTo(200);
            assertThat(data(schedule).get("published").size()).as(role).isZero();
            assertThat(schedule.body()).as(role).doesNotContain("SENSITIVE-MATRIX-WORK", hiddenId);
            assertThat(request(actor, "GET", base + "/schedule/capacity?weekStart=" + week, null, null, null)
                    .statusCode()).as(role).isEqualTo(role.equals("MANAGER") ? 200 : 403);
            var requirement = request(actor, "POST", base + "/work-items",
                    JSON.writeValueAsString(Map.of("type", "REQUIREMENT", "title", "角色需求", "description", "需求说明",
                            "acceptanceCriteria", "验收标准", "priority", 2)), "application/json", csrf(actor));
            assertThat(requirement.statusCode()).as(role).isEqualTo(java.util.Set.of("PRODUCT", "MANAGER").contains(role) ? 201 : 403);
            var design = request(actor, "POST", base + "/documents",
                    JSON.writeValueAsString(Map.of("type", "UI", "title", "角色设计", "body", "设计说明",
                            "linkUrl", "https://example.org/mockup", "linkKind", "FIXED")),
                    "application/json", csrf(actor));
            assertThat(design.statusCode()).as(role).isEqualTo(java.util.Set.of("PRODUCT", "DESIGN", "MANAGER").contains(role) ? 201 : 403);
            assertThat(request(actor, "PUT", base + "/schedule/draft",
                    JSON.writeValueAsString(Map.of("revision", 1, "itemId", publicId, "userId", adminId,
                            "workDate", week, "hours", 1)), "application/json", csrf(actor)).statusCode())
                    .as(role).isEqualTo(role.equals("MANAGER") ? 200 : 403);
        }
    }
}
