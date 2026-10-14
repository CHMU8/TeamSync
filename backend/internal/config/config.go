package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

type Config struct {
	Vendor, DSN, URL, User, Password, MigrationUser, MigrationPassword, MigrationSQL string
	Bind, Port, FileDir, WebDir, Environment, PublicURL                              string
	SecureCookie                                                                     bool
	PoolSize                                                                         int
	SessionTTL                                                                       time.Duration
	MigrationTarget                                                                  int
	GitLabBaseURLs, GitLabTokenKey                                                   string
}

func Env(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	return fallback
}

func Load() (Config, error) {
	c := Config{Vendor: strings.Split(Env("SPRING_PROFILES_ACTIVE", "postgresql"), ",")[0],
		URL: Env("TEAMSYNC_DB_URL", ""), User: Env("TEAMSYNC_DB_USERNAME", "teamsync_app"), Password: Env("TEAMSYNC_DB_PASSWORD", ""),
		MigrationUser: Env("TEAMSYNC_MIGRATION_USERNAME", "teamsync_migrator"), MigrationPassword: Env("TEAMSYNC_MIGRATION_PASSWORD", ""),
		MigrationSQL: Env("TEAMSYNC_MIGRATION_INIT_SQL", "SET ROLE teamsync_owner"), Bind: Env("TEAMSYNC_BIND_ADDRESS", "127.0.0.1"), Port: Env("TEAMSYNC_PORT", "8080"),
		FileDir: Env("TEAMSYNC_FILE_DIR", ".runtime/attachments"), WebDir: Env("TEAMSYNC_WEB_DIR", ""), Environment: Env("TEAMSYNC_ENVIRONMENT", ""),
		PublicURL:    strings.TrimRight(Env("TEAMSYNC_PUBLIC_URL", ""), "/"),
		SecureCookie: Env("TEAMSYNC_SECURE_COOKIE", "false") == "true", PoolSize: 4, SessionTTL: 30 * time.Minute}
	c.GitLabBaseURLs, c.GitLabTokenKey = Env("TEAMSYNC_GITLAB_BASE_URLS", ""), Env("TEAMSYNC_GITLAB_TOKEN_KEY", "")
	if c.Vendor != "postgresql" && c.Vendor != "mysql" {
		return c, errors.New("SPRING_PROFILES_ACTIVE 必须为 postgresql 或 mysql")
	}
	if c.PublicURL != "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return c, errors.New("TEAMSYNC_PUBLIC_URL 必须为不含路径、凭据和查询参数的 HTTP/HTTPS 站点地址")
		}
	}
	if value := Env("TEAMSYNC_DB_POOL_SIZE", "4"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 100 {
			return c, errors.New("数据库连接池大小不正确")
		}
		c.PoolSize = n
	}
	if _, err := strconv.ParseUint(c.Port, 10, 16); err != nil || c.Port == "0" {
		return c, errors.New("应用端口不正确")
	}
	var err error
	if target := Env("TEAMSYNC_MIGRATION_TARGET", ""); target != "" {
		c.MigrationTarget, err = strconv.Atoi(target)
		if err != nil || c.MigrationTarget < 1 {
			return c, errors.New("迁移目标版本不正确")
		}
	}
	c.FileDir, err = filepath.Abs(c.FileDir)
	if err != nil {
		return c, err
	}
	if c.WebDir != "" {
		c.WebDir, err = filepath.Abs(c.WebDir)
		if err != nil {
			return c, err
		}
	}
	c.DSN, err = ConnectionString(c.Vendor, c.URL, c.User, c.Password)
	return c, err
}

func ConnectionString(vendor, raw, user, password string) (string, error) {
	raw = strings.TrimPrefix(raw, "jdbc:")
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || len(u.Path) < 2 || u.User != nil {
		return "", errors.New("请提供不含内嵌口令的数据库连接地址")
	}
	if u.Scheme != vendor {
		return "", errors.New("数据库类型与连接地址不匹配")
	}
	query := u.Query()
	if vendor == "postgresql" {
		if schema := query.Get("currentSchema"); schema != "" {
			query.Del("currentSchema")
			query.Set("search_path", schema)
		}
		if query.Get("sslmode") == "" {
			query.Set("sslmode", "disable")
		}
		query.Set("timezone", "UTC")
		u.User = url.UserPassword(user, password)
		// PostgreSQL URI parameters follow libpq URI escaping: '+' is literal.
		// url.Values.Encode uses form escaping, which would turn option spaces into '+'.
		u.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
		return u.String(), nil
	}
	m := mysql.NewConfig()
	m.User = user
	m.Passwd = password
	m.Net = "tcp"
	port := u.Port()
	if port == "" {
		port = "3306"
	}
	m.Addr = net.JoinHostPort(u.Hostname(), port)
	m.DBName = strings.TrimPrefix(u.Path, "/")
	m.ParseTime = true
	m.Loc = time.UTC
	m.MultiStatements = false
	m.Params = map[string]string{"charset": "utf8mb4", "time_zone": "'+00:00'"}
	if mode := query.Get("sslMode"); mode != "" && mode != "DISABLED" {
		m.TLSConfig = "true"
	}
	return m.FormatDSN(), nil
}

func (c Config) Migration() (Config, error) {
	c.User = c.MigrationUser
	c.Password = c.MigrationPassword
	dsn, err := ConnectionString(c.Vendor, c.URL, c.User, c.Password)
	c.DSN = dsn
	return c, err
}
