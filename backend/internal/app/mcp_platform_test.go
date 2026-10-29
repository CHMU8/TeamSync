package app

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func TestPlatformCatalogCoversBusinessRoutes(t *testing.T) {
	a := New(config.Config{}, nil)
	seen := map[string]bool{}
	business := 0
	for _, route := range a.Routes {
		key := route.Method + " " + route.Pattern
		seen[key] = true
		if !aiPlatformRoute(&route) {
			continue
		}
		business++
		if route.Method != "GET" && platformRequestGuides[key] == "" && !aiMultipartRoute(&route) && !(route.Method == "DELETE" && (route.Pattern == "/api/v1/projects/{projectId}" || strings.HasSuffix(route.Pattern, "/subsystems/{subsystemId}"))) {
			t.Errorf("missing request guide: %s", key)
		}
	}
	for key := range platformRequestGuides {
		if !seen[key] {
			t.Errorf("guide for nonexistent route: %s", key)
		}
	}
	for name, shortcut := range platformShortcuts() {
		if !seen[shortcut.Operation] {
			t.Errorf("shortcut %s has nonexistent operation %s", name, shortcut.Operation)
		}
	}
	t.Logf("platform operations=%d, read tools=%d, read/write tools=%d", business, expectedReadMCPTools(), len(mcpToolDefinitions()))
}

func TestPlatformPathRejectsTraversalAndUnmatchedParameters(t *testing.T) {
	route := &Route{Method: "GET", Pattern: "/api/v1/projects/{projectId}"}
	for _, value := range []string{"../users", "..", "%2e%2e", "a/b", "a\\b", "x?admin=true", "x#admin", ""} {
		t.Run(value, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("unsafe path accepted")
				}
			}()
			aiOperationPath(route, Object{"pathParams": Object{"projectId": value}})
		})
	}
	path := aiOperationPath(route, Object{"pathParams": Object{"projectId": "test-id"}, "query": Object{"q": "a & b", "subsystemId": nil}})
	if path != "/api/v1/projects/test-id?q=a+%26+b&subsystemId=" {
		t.Fatal(path)
	}
}

func TestPlatformMultipartAndReceiptDoNotContainSecrets(t *testing.T) {
	buf, kind := aiMultipartBody(Object{"files": []any{Object{"fileName": "测试.pdf", "contentBase64": base64.StdEncoding.EncodeToString([]byte("%PDF-test"))}}})
	if !strings.HasPrefix(kind, "multipart/form-data;") || !strings.Contains(buf.String(), "%PDF-test") {
		t.Fatal("multipart encoding failed")
	}
	data := platformReceipt(Object{"secret": "sensitive-value", "webhookSecret": "other-secret", "token": Object{"id": "token-id"}, "draft": Object{"body": "private-content"}}, nil)
	if data.String("resultId") != "token-id" || data["secret"] != nil || data["webhookSecret"] != nil || data["draft"] != nil {
		t.Fatal("receipt leaked business data")
	}
}

func expectedReadMCPTools() int {
	n := 0
	for _, def := range mcpToolDefinitions() {
		if !def.Write {
			n++
		}
	}
	return n
}
