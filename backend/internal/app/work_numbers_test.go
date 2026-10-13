package app

import (
	"context"
	"fmt"
	"net/url"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func TestWorkNumberParsing(t *testing.T) {
	for _, value := range []string{"1", "2977", "9007199254740991"} {
		if number, ok := parseWorkNumber(value); !ok || strconv.FormatInt(number, 10) != value {
			t.Fatalf("valid work number rejected: %s", value)
		}
	}
	for _, value := range []string{"", "0", "01", "-1", "1.0", "1e3", " 1", "9007199254740992", "999999999999999999999"} {
		if _, ok := parseWorkNumber(value); ok {
			t.Fatalf("invalid work number accepted: %s", value)
		}
	}
	if number, ok := workNumberSearch(" #2977 "); !ok || number != 2977 {
		t.Fatal("human work-number search was not recognized")
	}
}

func testWorkNumbers(t *testing.T, c config.Config, store *Store, admin, outsider *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	t.Run("work_numbers", func(t *testing.T) {
		testWorkNumbersInScope(t, c, store, admin, outsider, clients, users, adminID)
	})
}

func testWorkNumbersInScope(t *testing.T, c config.Config, store *Store, admin, outsider *apiClient, clients map[string]*apiClient, users map[string]string, adminID string) {
	admin.t, outsider.t = t, t
	dev := clients["DEVELOPMENT"]
	dev.t = t
	ctx := context.Background()
	one := func(q string, args ...any) Object { return store.One(ctx, store.DB, q, args...) }
	createProject := func(name string) Object {
		p := object(admin.call("POST", "/api/v1/projects", Object{"name": name}).expect(t, 201).O()["project"])
		admin.call("POST", "/api/v1/projects/"+p.String("id")+"/members", Object{"userId": users["DEVELOPMENT"], "roles": []string{"DEVELOPMENT"}}).expect(t, 201)
		t.Cleanup(func() {
			admin.t = t
			if one("SELECT id FROM ts_project WHERE id=?", p["id"]) == nil {
				return
			}
			base := "/api/v1/projects/" + p.String("id")
			preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
			admin.call("DELETE", base, Object{"confirmName": p["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
		})
		return p
	}
	p, other := createProject("工单编号甲项目"), createProject("工单编号乙项目")
	create := func(project, title string) Object {
		return object(admin.call("POST", "/api/v1/projects/"+project+"/work-items", Object{"type": "TASK", "title": title, "description": "隔离数据库编号验证", "priority": 2, "ownerId": users["DEVELOPMENT"]}).expect(t, 201).O()["item"])
	}
	a := create(p.String("id"), "数字编号工单")
	b := create(p.String("id"), "标题包含编号 "+a.String("workNumber"))
	d := create(other.String("id"), "另一个项目的数字编号")
	ref := "/api/v1/work-items/" + a.String("workNumber")

	t.Run("work_numbers_global_lookup_search_and_permission", func(t *testing.T) {
		if a.Int("workNumber") < 1 || b.Int("workNumber") <= a.Int("workNumber") || d.Int("workNumber") <= b.Int("workNumber") {
			t.Fatal("work numbers are not global and monotonic")
		}
		for _, reference := range []string{a.String("workNumber"), a.String("id")} {
			actual := object(dev.call("GET", "/api/v1/work-items/"+reference, nil).expect(t, 200).O()["item"])
			if actual.String("id") != a.String("id") || actual.Int("workNumber") != a.Int("workNumber") {
				t.Fatal("short reference resolved a different work item")
			}
		}
		outsider.call("GET", ref, nil).expect(t, 404)
		dev.call("GET", "/api/v1/work-items/0", nil).expect(t, 404)
		dev.call("GET", "/api/v1/work-items/not-a-number", nil).expect(t, 404)
		for _, query := range []string{a.String("workNumber"), "#" + a.String("workNumber")} {
			for _, endpoint := range []string{"/api/v1/search?kind=WORK&q=", "/api/v1/projects/" + p.String("id") + "/work-items?q="} {
				result := dev.call("GET", endpoint+url.QueryEscape(query), nil).expect(t, 200).O()
				rows := objects(result["items"])
				if result.Int("total") != 1 || len(rows) != 1 || rows[0].String("id") != a.String("id") || rows[0].Int("workNumber") != a.Int("workNumber") {
					t.Fatal("numeric search matched title text instead of the exact work number")
				}
			}
		}
		private := object(admin.call("POST", "/api/v1/projects/"+p.String("id")+"/subsystems", Object{"name": "编号受限范围", "restricted": true, "memberIds": []string{adminID}}).expect(t, 201).O()["subsystem"])
		hidden := object(admin.call("POST", "/api/v1/projects/"+p.String("id")+"/work-items", Object{"type": "TASK", "title": "不可见工单", "description": "不通过编号绕过授权", "priority": 2, "subsystemId": private["id"], "ownerId": adminID}).expect(t, 201).O()["item"])
		dev.call("GET", "/api/v1/work-items/"+hidden.String("workNumber"), nil).expect(t, 404)
		dev.call("GET", "/api/v1/work-items/"+hidden.String("id"), nil).expect(t, 404)
		if dev.call("GET", "/api/v1/search?kind=WORK&q="+hidden.String("workNumber"), nil).expect(t, 200).O().Int("total") != 0 {
			t.Fatal("work-number search exposed a private item")
		}
	})
	t.Run("work_numbers_concurrent_creation_and_no_reuse_after_deletion", func(t *testing.T) {
		before := one("SELECT last_number FROM ts_work_number_counter WHERE id=1").Int("last_number")
		results := make(chan apiResult, 12)
		var wait sync.WaitGroup
		for i := range 12 {
			wait.Add(1)
			go func(index int) {
				defer wait.Done()
				project := p.String("id")
				if index%2 == 1 {
					project = other.String("id")
				}
				results <- admin.call("POST", "/api/v1/projects/"+project+"/work-items", Object{"type": "TASK", "title": fmt.Sprintf("并发编号 %d", index), "description": "隔离并发验证", "priority": 2})
			}(i)
		}
		wait.Wait()
		close(results)
		seen := map[int64]bool{}
		for response := range results {
			w := object(response.expect(t, 201).O()["item"])
			n := w.Int("workNumber")
			if n <= before || seen[n] {
				t.Fatal("concurrent creation repeated or reused a global work number")
			}
			seen[n] = true
		}
		if len(seen) != 12 {
			t.Fatal("concurrent creation lost work items")
		}
		last := create(other.String("id"), "删除前最高编号")
		base := "/api/v1/projects/" + other.String("id")
		preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		admin.call("DELETE", base, Object{"confirmName": other["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
		if create(p.String("id"), "删除后新工单").Int("workNumber") <= last.Int("workNumber") {
			t.Fatal("deleting the highest-numbered work item reused its number")
		}
	})
	t.Run("work_numbers_v13_backfill_preserves_existing_work", func(t *testing.T) {
		name := "teamsync_test_numbers_" + strings.ReplaceAll(id(), "-", "")
		store.Exec(ctx, store.DB, "CREATE DATABASE "+name)
		legacy := c
		u, err := url.Parse(strings.TrimPrefix(c.URL, "jdbc:"))
		if err != nil {
			t.Fatal(err)
		}
		u.Path = "/" + name
		legacy.URL = "jdbc:" + u.String()
		legacy.DSN, err = config.ConnectionString(legacy.Vendor, legacy.URL, legacy.User, legacy.Password)
		if err != nil {
			t.Fatal(err)
		}
		legacy.MigrationTarget = 13
		if err := Migrate(legacy); err != nil {
			t.Fatal(err)
		}
		copyStore, err := Open(legacy)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			copyStore.DB.Close()
			store.Exec(ctx, store.DB, "DROP DATABASE "+name)
		}()
		insert := func(table string, row Object) {
			columns := make([]string, 0, len(row))
			for col := range row {
				columns = append(columns, col)
			}
			sort.Strings(columns)
			args := make([]any, 0, len(columns))
			for _, col := range columns {
				value := row[col]
				if c.Vendor == "mysql" && strings.HasSuffix(col, "_at") {
					if text, ok := value.(string); ok {
						if stamp, err := time.Parse(time.RFC3339Nano, text); err == nil {
							value = stamp.UTC().Format("2006-01-02 15:04:05.999999")
						}
					}
				}
				args = append(args, value)
			}
			copyStore.Exec(ctx, copyStore.DB, "INSERT INTO "+table+"("+strings.Join(columns, ",")+") VALUES("+strings.TrimSuffix(strings.Repeat("?,", len(columns)), ",")+")", args...)
		}
		for _, row := range store.Query(ctx, store.DB, "SELECT * FROM ts_user ORDER BY id") {
			insert("ts_user", row)
		}
		insert("ts_project", one("SELECT * FROM ts_project WHERE id=?", p["id"]))
		before := Rows{}
		for _, w := range []Object{a, b} {
			row := one("SELECT * FROM ts_work_item WHERE id=?", w["id"])
			delete(row, "work_number")
			before = append(before, row)
			insert("ts_work_item", row)
		}
		legacy.MigrationTarget = 0
		if err := Migrate(legacy); err != nil {
			t.Fatal(err)
		}
		if err := Migrate(legacy); err != nil {
			t.Fatal(err)
		}
		seen := map[int64]bool{}
		for _, original := range before {
			row := copyStore.One(ctx, copyStore.DB, "SELECT * FROM ts_work_item WHERE id=?", original["id"])
			n := row.Int("work_number")
			seen[n] = true
			delete(row, "work_number")
			if !reflect.DeepEqual(row, original) || n < 1 || n > 2 {
				t.Fatal("backfill altered existing work fields or assigned invalid numbers")
			}
		}
		if len(seen) != 2 || copyStore.One(ctx, copyStore.DB, "SELECT last_number FROM ts_work_number_counter WHERE id=1").Int("last_number") != 2 {
			t.Fatal("backfill did not initialize a unique global counter")
		}
	})
}
