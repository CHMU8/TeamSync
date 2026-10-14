package app

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var manualSHA = regexp.MustCompile(`^[a-fA-F0-9]{7,64}$`)
var manualCommitPath = regexp.MustCompile(`/(?:commit|commits)/([a-fA-F0-9]{7,64})/?$`)

// These are user-supplied references, not GitLab-verified changes. Saving them
// never accesses a repository, network connection, or repository credentials.
func manualCodeInputs(body Object, verifiedCount int) []string {
	values := body.Strings("manualCodeReferences")
	if len(values) > 10 {
		invalid("CODE_REFERENCES_INVALID", "每次最多关联 10 条代码引用")
	}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if length(value) > 2048 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
			invalid("CODE_REFERENCE_INVALID", "每条代码引用应为不超过 2048 个字符的单行文本")
		}
		if manualSHA.MatchString(value) {
			value = strings.ToLower(value)
		}
		if strings.HasPrefix(strings.ToLower(value), "http://") || strings.HasPrefix(strings.ToLower(value), "https://") {
			u, err := url.Parse(value)
			if err != nil || u.Hostname() == "" || u.User != nil {
				invalid("CODE_REFERENCE_INVALID", "请填写有效且不含账号密码的代码链接")
			}
		}
		if !contains(out, value) {
			out = append(out, value)
		}
	}
	if len(out)+verifiedCount > 10 {
		invalid("CODE_REFERENCES_INVALID", "手动引用与已核验记录每次合计最多 10 条")
	}
	return out
}

func manualCodeHash(values []string) string {
	sorted := append([]string{}, values...)
	sort.Strings(sorted)
	return codeJSON(sorted)
}

func manualCodeURL(value string) string {
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	return u.String()
}

func manualCodeSHA(value string) string {
	if manualSHA.MatchString(value) {
		return strings.ToLower(value)
	}
	if link := manualCodeURL(value); link != "" {
		u, _ := url.Parse(link)
		if match := manualCommitPath.FindStringSubmatch(u.Path); match != nil {
			return strings.ToLower(match[1])
		}
	}
	return ""
}

func (r *Request) linkManualCode(w Object, comment, value string) string {
	key := secretHash(value)
	old := r.one("SELECT * FROM ts_code_reference WHERE item_id=? AND comment_key=? AND manual_key=?", w.String("id"), comment, key)
	if old != nil && old.Bool("enabled") {
		return old.String("id")
	}
	rid := old.String("id")
	if rid == "" {
		rid = id()
		r.exec(`INSERT INTO ts_code_reference(id,item_id,comment_id,comment_key,scope_id,manual_value,manual_key,manual_sha,enabled,created_by,source,created_at,updated_at) VALUES(?,?,?,?,NULL,?,?,?,TRUE,?,?,?,?)`, rid, w.String("id"), nullable(comment), comment, value, key, manualCodeSHA(value), r.actor(), "MANUAL_INPUT", now(), now())
	} else {
		r.exec("UPDATE ts_code_reference SET enabled=TRUE,created_by=?,source='MANUAL_INPUT',updated_at=? WHERE id=?", r.actor(), now(), rid)
	}
	r.exec("INSERT INTO ts_code_link_event(id,reference_id,item_id,actor_id,action,source,note,created_at) VALUES(?,?,?,?,?,?,?,?)", id(), rid, w.String("id"), r.actor(), "LINKED", "MANUAL_INPUT", "手动填写代码引用（未核验）", now())
	return rid
}

func manualCodeView(w, link Object) Object {
	// Empty legacy display fields keep older open clients readable without
	// inventing a repository, branch, Git author, or verified change metadata.
	return Object{
		"id": link["id"], "kind": "MANUAL", "manualInput": link["manual_value"], "verification": "UNVERIFIED",
		"projectId": w["project_id"], "subsystemId": w["subsystem_id"],
		"url": manualCodeURL(link.String("manual_value")), "sha": link.String("manual_sha"), "title": link["manual_value"], "state": "UNVERIFIED",
		"bindingId": "", "repositoryId": "", "repositoryName": "", "branchName": "", "authorName": "", "source": "MANUAL_INPUT", "matchedPaths": []string{}, "mapping": Object{},
	}
}

func codeLinkView(w, link, view Object) Object {
	view["referenceId"], view["commentId"], view["linkedBy"], view["linkedByName"], view["linkSource"], view["linkedAt"], view["sourceUrl"] = link["id"], link["comment_id"], link["created_by"], link["linked_by_name"], link["source"], link["updated_at"], workCommentURL(w, link.String("comment_id"))
	return view
}

func (r *Request) findManualCode(sha string) (Rows, bool) {
	rows := r.query(`SELECT w.*,cr.id AS manual_ref_id,cr.manual_value,cr.manual_sha,cr.comment_id AS linked_comment_id,cr.created_by AS linked_by_id,cr.source AS link_source,cr.updated_at AS linked_at,author.display_name AS linked_by_name
 FROM ts_code_reference cr JOIN ts_work_item w ON w.id=cr.item_id
 JOIN ts_project_member pm ON pm.project_id=w.project_id AND pm.user_id=?
 LEFT JOIN ts_subsystem sub ON sub.project_id=w.project_id AND sub.id=w.subsystem_id
 LEFT JOIN ts_subsystem_member sm ON sm.project_id=w.project_id AND sm.subsystem_id=w.subsystem_id AND sm.user_id=?
 LEFT JOIN ts_user author ON author.id=cr.created_by
 WHERE cr.scope_id IS NULL AND cr.enabled=TRUE AND cr.manual_sha<>''
 AND (w.subsystem_id IS NULL OR sub.restricted=FALSE OR sm.user_id IS NOT NULL)
 AND (cr.manual_sha LIKE ? OR ? LIKE CONCAT(cr.manual_sha,'%')) ORDER BY cr.updated_at DESC,cr.id LIMIT 101`, r.actor(), r.actor(), sha+"%", sha)
	truncated := len(rows) > 100
	if truncated {
		rows = rows[:100]
	}
	out := Rows{}
	for _, w := range rows {
		link := Object{"id": w["manual_ref_id"], "manual_value": w["manual_value"], "manual_sha": w["manual_sha"], "comment_id": w["linked_comment_id"], "created_by": w["linked_by_id"], "source": w["link_source"], "updated_at": w["linked_at"], "linked_by_name": w["linked_by_name"]}
		view := codeLinkView(w, link, manualCodeView(w, link))
		out = append(out, Object{"reference": view, "item": workSummary(w), "commentId": link["comment_id"], "sourceUrl": view["sourceUrl"]})
	}
	return out, truncated
}
