package app

import (
	"context"
	"database/sql"
	"fmt"
	"hash/crc32"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
	"github.com/CHMU8/TeamSync/backend/migrations"
)

// FlywayChecksum keeps all historical V1..V7 checksums compatible with Flyway.
func FlywayChecksum(data []byte) int32 {
	text := strings.TrimPrefix(string(data), "\ufeff")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return int32(crc32.ChecksumIEEE([]byte(strings.ReplaceAll(text, "\n", ""))))
}
func SQLStatements(source string) []string {
	out := []string{}
	var buf strings.Builder
	quote := byte(0)
	lineComment, blockComment := false, false
	for i := 0; i < len(source); i++ {
		c := source[i]
		if lineComment {
			if c == '\n' {
				lineComment = false
				buf.WriteByte('\n')
			}
			continue
		}
		if blockComment {
			if c == '*' && i+1 < len(source) && source[i+1] == '/' {
				blockComment = false
				i++
				buf.WriteByte(' ')
			}
			continue
		}
		if quote != 0 {
			buf.WriteByte(c)
			if c == quote {
				if i+1 < len(source) && source[i+1] == quote {
					buf.WriteByte(source[i+1])
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		if c == '\'' || c == '"' || c == '`' {
			quote = c
			buf.WriteByte(c)
		} else if c == '-' && i+1 < len(source) && source[i+1] == '-' {
			lineComment = true
			i++
		} else if c == '/' && i+1 < len(source) && source[i+1] == '*' {
			blockComment = true
			i++
		} else if c == ';' {
			if s := strings.TrimSpace(buf.String()); s != "" {
				out = append(out, s)
			}
			buf.Reset()
		} else {
			buf.WriteByte(c)
		}
	}
	if s := strings.TrimSpace(buf.String()); s != "" {
		out = append(out, s)
	}
	return out
}
func databaseAction(c config.Config, action func(*Store) error) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			if e, ok := failure.(Error); ok {
				err = fmt.Errorf("%s: %s", e.Code, e.Message)
			} else {
				err = fmt.Errorf("数据库操作失败（%T），请检查数据库目标、权限及表结构", failure)
			}
		}
	}()
	store, err := Open(c)
	if err != nil {
		return err
	}
	defer store.DB.Close()
	return action(store)
}
func Migrate(c config.Config) error {
	mc, err := c.Migration()
	if err != nil {
		return err
	}
	mc.PoolSize = 2
	return databaseAction(mc, func(s *Store) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		conn, err := s.DB.Conn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		table := "flyway_schema_history"
		if c.Vendor == "postgresql" {
			if mc.MigrationSQL != "" {
				s.Exec(ctx, conn, mc.MigrationSQL)
			}
			s.Exec(ctx, conn, "SELECT pg_advisory_lock(72653149001)")
			defer s.Exec(context.Background(), conn, "SELECT pg_advisory_unlock(72653149001)")
			s.Exec(ctx, conn, "CREATE SCHEMA IF NOT EXISTS teamsync_meta")
			s.Exec(ctx, conn, "CREATE SCHEMA IF NOT EXISTS teamsync")
			table = "teamsync_meta.flyway_schema_history"
			s.Exec(ctx, conn, "CREATE TABLE IF NOT EXISTS "+table+" (installed_rank INTEGER NOT NULL PRIMARY KEY,version VARCHAR(50),description VARCHAR(200) NOT NULL,type VARCHAR(20) NOT NULL,script VARCHAR(1000) NOT NULL,checksum INTEGER,installed_by VARCHAR(100) NOT NULL,installed_on TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,execution_time INTEGER NOT NULL,success BOOLEAN NOT NULL)")
		} else {
			lock := s.One(ctx, conn, "SELECT GET_LOCK('teamsync_schema_migrations',30) AS locked")
			if lock.Int("locked") != 1 {
				return fmt.Errorf("无法获得数据库迁移锁")
			}
			defer s.One(context.Background(), conn, "SELECT RELEASE_LOCK('teamsync_schema_migrations') AS released")
			s.Exec(ctx, conn, "CREATE TABLE IF NOT EXISTS "+table+" (installed_rank INT NOT NULL PRIMARY KEY,version VARCHAR(50),description VARCHAR(200) NOT NULL,type VARCHAR(20) NOT NULL,script VARCHAR(1000) NOT NULL,checksum INT,installed_by VARCHAR(100) NOT NULL,installed_on TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,execution_time INT NOT NULL,success BOOLEAN NOT NULL) ENGINE=InnoDB")
		}
		files, err := fs.Glob(migrations.Files, c.Vendor+"/V*.sql")
		if err != nil {
			return err
		}
		versionNumber := func(file string) int {
			n, _ := strconv.Atoi(strings.TrimPrefix(strings.SplitN(path.Base(file), "__", 2)[0], "V"))
			return n
		}
		sort.Slice(files, func(i, j int) bool { return versionNumber(files[i]) < versionNumber(files[j]) })
		if c.MigrationTarget > versionNumber(files[len(files)-1]) {
			return fmt.Errorf("迁移目标版本超出当前程序支持范围")
		}
		known := map[string]bool{}
		for _, file := range files {
			parts := strings.SplitN(path.Base(file), "__", 2)
			known[strings.TrimPrefix(parts[0], "V")] = true
		}
		history := s.Query(ctx, conn, "SELECT * FROM "+table+" ORDER BY installed_rank")
		applied := map[string]Object{}
		rank := int64(0)
		for _, row := range history {
			if !row.Bool("success") {
				return fmt.Errorf("存在未完成的数据库迁移，请先核验恢复后再执行")
			}
			if row.Int("installed_rank") > rank {
				rank = row.Int("installed_rank")
			}
			version := row.String("version")
			// Flyway schema creation has a NULL version and checksum. Keep it unchanged.
			if version == "" && row.String("type") == "SCHEMA" && row["checksum"] == nil {
				continue
			}
			if c.MigrationTarget > 0 {
				n, _ := strconv.Atoi(version)
				if n > c.MigrationTarget {
					return fmt.Errorf("迁移目标低于已安装版本，拒绝降级")
				}
			}
			if !known[version] {
				return fmt.Errorf("数据库包含当前程序未知的迁移版本 %s", version)
			}
			applied[version] = row
			if row.Int("installed_rank") > rank {
				rank = row.Int("installed_rank")
			}
		}
		if len(history) == 0 {
			count := s.One(ctx, conn, "SELECT COUNT(*) AS total FROM information_schema.tables WHERE table_schema=? AND table_name='ts_user'", func() string {
				if c.Vendor == "postgresql" {
					return "teamsync"
				}
				u, _ := url.Parse(strings.TrimPrefix(c.URL, "jdbc:"))
				return strings.TrimPrefix(u.Path, "/")
			}())
			if count.Int("total") > 0 {
				return fmt.Errorf("数据库已有业务表但缺少迁移记录，拒绝自动基线或覆盖")
			}
		}
		for _, file := range files {
			script := path.Base(file)
			if c.MigrationTarget > 0 && versionNumber(file) > c.MigrationTarget {
				continue
			}
			parts := strings.SplitN(script, "__", 2)
			version := strings.TrimPrefix(parts[0], "V")
			data, err := migrations.Files.ReadFile(file)
			if err != nil {
				return err
			}
			checksum := FlywayChecksum(data)
			if row := applied[version]; row != nil {
				if row.String("script") != script || row.Int("checksum") != int64(checksum) {
					return fmt.Errorf("迁移 V%s 校验和不一致，拒绝修改历史记录", version)
				}
				continue
			}
			rank++
			description := strings.ReplaceAll(strings.TrimSuffix(parts[1], ".sql"), "_", " ")
			started := time.Now()
			if c.Vendor == "postgresql" {
				tx, err := conn.BeginTx(ctx, &sql.TxOptions{})
				if err != nil {
					return err
				}
				finished := false
				func() {
					defer func() {
						if !finished {
							_ = tx.Rollback()
						}
					}()
					for _, statement := range SQLStatements(string(data)) {
						s.Exec(ctx, tx, statement)
					}
					s.Exec(ctx, tx, "INSERT INTO "+table+"(installed_rank,version,description,type,script,checksum,installed_by,execution_time,success) VALUES(?,?,?,'SQL',?,?,?,?,TRUE)", rank, version, description, script, checksum, mc.User, time.Since(started).Milliseconds())
					must(tx.Commit())
					finished = true
				}()
			} else {
				s.Exec(ctx, conn, "INSERT INTO "+table+"(installed_rank,version,description,type,script,checksum,installed_by,execution_time,success) VALUES(?,?,?,'SQL',?,?,?,0,FALSE)", rank, version, description, script, checksum, mc.User)
				for _, statement := range SQLStatements(string(data)) {
					s.Exec(ctx, conn, statement)
				}
				s.Exec(ctx, conn, "UPDATE "+table+" SET success=TRUE,execution_time=? WHERE installed_rank=?", time.Since(started).Milliseconds(), rank)
			}
		}
		return nil
	})
}
func withAdminTransaction(c config.Config, action func(*Request) error) error {
	return databaseAction(c, func(s *Store) error {
		tx, err := s.DB.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		r := &Request{App: &App{Config: c, Store: s}, HTTP: maintenanceRequest(), Tx: tx}
		r.serializePermissions()
		if err := action(r); err != nil {
			return err
		}
		return tx.Commit()
	})
}
func Bootstrap(c config.Config, username, password, name string) error {
	return withAdminTransaction(c, func(r *Request) error {
		username = strings.ToLower(strings.TrimSpace(username))
		if !validUsername(username) || strings.TrimSpace(name) == "" || length(name) > 100 {
			return fmt.Errorf("初始化管理员账号参数不正确")
		}
		validatePassword(password)
		if r.count("SELECT COUNT(*) FROM ts_user") != 0 {
			return nil
		}
		r.exec("INSERT INTO ts_user(id,username,display_name,password_hash,enabled,platform_admin,credential_revision,created_at) VALUES(?,?,?,?,TRUE,TRUE,0,?)", id(), username, strings.TrimSpace(name), passwordHash(password), now())
		return nil
	})
}

const DevelopmentProjectID = "9b51d87c-6cf1-4e03-9d49-6b2a7c65a820"

func DevelopmentAccounts(c config.Config, reset bool) error {
	u, err := url.Parse(strings.TrimPrefix(c.URL, "jdbc:"))
	if err != nil || c.Environment != "development" || !contains([]string{"127.0.0.1", "localhost", "::1"}, u.Hostname()) {
		return fmt.Errorf("开发账号初始化仅允许 development 环境和回环地址数据库")
	}
	return withAdminTransaction(c, func(r *Request) error {
		initialized := r.count("SELECT COUNT(*) FROM ts_project WHERE id=?", DevelopmentProjectID) > 0
		if initialized && !reset {
			return nil
		}
		specs := []struct {
			Username, Name, Role string
			Admin                bool
		}{{"admin", "管理员", "MANAGER", true}, {"kaifa", "开发", "DEVELOPMENT", false}, {"ceshi", "测试", "TEST", false}, {"chanpin", "产品", "PRODUCT", false}, {"ui", "UI", "DESIGN", false}, {"xiangmu", "项目经理", "MANAGER", false}}
		users := []string{}
		for _, spec := range specs {
			u := r.one("SELECT * FROM ts_user WHERE username=? FOR UPDATE", spec.Username)
			hash := passwordHash("123456")
			if u == nil {
				uid := id()
				r.exec("INSERT INTO ts_user(id,username,display_name,password_hash,enabled,platform_admin,credential_revision,created_at) VALUES(?,?,?,?,TRUE,?,0,?)", uid, spec.Username, spec.Name, hash, spec.Admin, now())
				users = append(users, uid)
			} else {
				users = append(users, u.String("id"))
				if !initialized {
					r.exec("UPDATE ts_user SET display_name=?,password_hash=?,enabled=TRUE,platform_admin=?,credential_revision=credential_revision+1 WHERE id=?", spec.Name, hash, spec.Admin, u["id"])
				} else {
					r.exec("UPDATE ts_user SET password_hash=?,credential_revision=credential_revision+1 WHERE id=?", hash, u["id"])
				}
			}
		}
		if !initialized {
			r.exec("INSERT INTO ts_project(id,project_key,name,description,priority,status,owner_id,created_at,revision,creator_id) VALUES(?,'TSDEV','TeamSync 开发项目','供开发环境登录与角色联调使用的初始项目。',2,'PLANNING',?,?,0,?)", DevelopmentProjectID, users[0], now(), users[0])
			for i, user := range users {
				r.exec("INSERT INTO ts_project_member(project_id,user_id,joined_at) VALUES(?,?,?)", DevelopmentProjectID, user, now())
				r.exec("INSERT INTO ts_project_role(project_id,user_id,role_code) VALUES(?,?,?)", DevelopmentProjectID, user, specs[i].Role)
			}
			r.User = Object{"id": users[0]}
			r.audit(DevelopmentProjectID, "PROJECT_CREATED", DevelopmentProjectID)
		}
		return nil
	})
}
func validUsername(value string) bool {
	if len(value) < 3 || len(value) > 64 {
		return false
	}
	for _, c := range value {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
func maintenanceRequest() *http.Request {
	r, err := http.NewRequest("GET", "http://localhost/maintenance", nil)
	must(err)
	return r
}
