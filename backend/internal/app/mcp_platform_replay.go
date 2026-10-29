package app

import "strings"

func (r *Request) aiLegacyReplayRoute() bool {
	for pattern := range aiFullReplayRoutes {
		method, path, _ := strings.Cut(pattern, " ")
		if method == r.HTTP.Method {
			if _, ok := pathMatch(path, r.HTTP.URL.Path); ok {
				return true
			}
		}
	}
	return false
}

func platformReceipt(data any, params map[string]string) Object {
	view := asObject(data)
	result := view.String("id")
	for _, key := range []string{"item", "document", "project", "subsystem", "release", "token", "repository", "plan", "skill"} {
		if result == "" {
			result = asObject(view[key]).String("id")
		}
	}
	out := Object{"platformReceipt": true, "applied": true, "note": "此操作已完成，本次未重复执行。详情请重新读取；密钥只在首次响应中返回。"}
	if result != "" {
		out["resultId"] = result
	}
	// This is enough to recheck document visibility without storing its body.
	if doc := asObject(view["document"]).String("id"); doc != "" {
		out["documentId"] = doc
	}
	if params["documentId"] != "" {
		out["documentId"] = params["documentId"]
	}
	return out
}

func (r *Request) checkPlatformReplay(receipt, data Object) {
	path := r.HTTP.URL.Path
	if strings.HasPrefix(path, "/api/v1/users") || path == "/api/v1/planning/settings" {
		r.admin()
	}
	if strings.HasPrefix(path, "/api/v1/code/repositories") {
		r.codeAdmin()
	}
	project := receipt.String("project_id")
	if project != "" {
		r.project(project)
		if sub := r.Params["subsystemId"]; sub != "" && r.HTTP.Method != "DELETE" {
			r.scope(project, sub, false)
		}
		if !strings.HasPrefix(r.HTTP.Header.Get("Content-Type"), "multipart/") {
			if sub := r.body().Text("subsystemId"); sub != "" {
				r.scope(project, sub, false)
			}
		}
		if doc := data.String("documentId"); doc != "" {
			// Work/release document links also carry documentId; only document
			// operations can contain draft attachment acknowledgements.
			if strings.Contains(path, "/documents/") || strings.HasSuffix(path, "/documents") {
				original := r.Params["documentId"]
				r.Params["documentId"] = doc
				d := r.document(false)
				if !r.canEditDocument(d) && (strings.HasSuffix(path, "/draft") || strings.Contains(path, "/attachments")) {
					missing()
				}
				r.Params["documentId"] = original
			}
		}
	}
}
