package config

import (
	"net/url"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
)

func TestPostgreSQLKeepsSchemaAndEscapesCredentials(t *testing.T) {
	dsn, err := ConnectionString("postgresql", "jdbc:postgresql://127.0.0.1:15432/teamsync?currentSchema=teamsync", "app", "a:@/secret")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	password, _ := u.User.Password()
	if password != "a:@/secret" || u.Query().Get("search_path") != "teamsync" || u.Query().Get("timezone") != "UTC" {
		t.Fatal("connection settings lost")
	}
}
func TestPostgreSQLOptionsKeepURISpacesAndLiteralPlus(t *testing.T) {
	dsn, err := ConnectionString("postgresql", "jdbc:postgresql://127.0.0.1:15432/teamsync?currentSchema=teamsync&options=-c%20TimeZone%3DUTC&application_name=TeamSync%2BGo", "app", "test")
	if err != nil {
		t.Fatal(err)
	}
	c, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if c.RuntimeParams["options"] != "-c TimeZone=UTC" || c.RuntimeParams["application_name"] != "TeamSync+Go" {
		t.Fatal("PostgreSQL URI options were form-escaped")
	}
}
func TestMySQLConnectionsUseUTCAndDisableMultiStatements(t *testing.T) {
	dsn, err := ConnectionString("mysql", "jdbc:mysql://127.0.0.1:13306/teamsync?sslMode=DISABLED", "app", "test")
	if err != nil {
		t.Fatal(err)
	}
	c, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if c.MultiStatements || !c.ParseTime || c.DBName != "teamsync" || c.Params["time_zone"] != "'+00:00'" {
		t.Fatal("unsafe MySQL defaults")
	}
}
func TestConnectionErrorsDoNotEchoCredentials(t *testing.T) {
	for _, raw := range []string{"postgresql://user:private@localhost/teamsync", "mysql://localhost/teamsync", "not-a-url"} {
		_, err := ConnectionString("postgresql", raw, "app", "secret")
		if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid or unsafe error")
		}
	}
}

func TestPublicURLIsAnOriginAndNeverEchoesEmbeddedCredentials(t *testing.T) {
	t.Setenv("SPRING_PROFILES_ACTIVE", "postgresql")
	t.Setenv("TEAMSYNC_DB_URL", "jdbc:postgresql://127.0.0.1/teamsync_test_config")
	t.Setenv("TEAMSYNC_MIGRATION_TARGET", "")
	t.Setenv("TEAMSYNC_PUBLIC_URL", "https://teamsync.example.internal/")
	c, err := Load()
	if err != nil || c.PublicURL != "https://teamsync.example.internal" {
		t.Fatal("canonical origin was not normalized")
	}
	for _, value := range []string{"https://user:private@example.internal", "https://example.internal/path", "https://example.internal?token=private", "https://invalid host", "file:///tmp/private"} {
		t.Setenv("TEAMSYNC_PUBLIC_URL", value)
		_, err := Load()
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Fatal("unsafe public URL accepted or echoed")
		}
	}
}
