package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

func (r *Request) requirementAcceptance(w Object) Object {
	if w.String("type") != "REQUIREMENT" {
		invalid("ACCEPTANCE_TYPE_INVALID", "仅需求需要检查子项验收情况")
	}
	project := w.String("project_id")
	visible := map[string]bool{}
	for _, item := range r.visibleWork(project) {
		visible[item.String("id")] = true
	}
	children := map[string]Rows{}
	for _, item := range r.query("SELECT * FROM ts_work_item WHERE project_id=? ORDER BY id", project) {
		children[item.String("parent_id")] = append(children[item.String("parent_id")], item)
	}
	pending := []string{w.String("id")}
	seen := map[string]bool{w.String("id"): true}
	items, versions := Rows{}, Rows{}
	unfinished, bugs, blocked := 0, 0, 0
	partial := false
	for len(pending) > 0 {
		current := pending[0]
		pending = pending[1:]
		for _, item := range children[current] {
			key := item.String("id")
			if seen[key] {
				continue
			}
			seen[key] = true
			pending = append(pending, key)
			if !visible[key] {
				partial = true
				continue
			}
			versions = append(versions, selected(item, "id", "revision", "status", "blocked"))
			ended := contains(terminal, item.String("status"))
			if item.String("type") == "BUG" && !ended {
				bugs++
			} else if !ended {
				unfinished++
			}
			if item.Bool("blocked") {
				blocked++
			}
			if !ended || item.Bool("blocked") {
				items = append(items, workSummary(item))
			}
		}
	}
	sort.Slice(versions, func(i, j int) bool { return versions[i].String("id") < versions[j].String("id") })
	payload, err := json.Marshal(Object{"actor": r.actor(), "parent": w["id"], "revision": w["revision"], "children": versions, "partial": partial})
	must(err)
	sum := sha256.Sum256(payload)
	return Object{"unfinishedItems": unfinished, "openBugs": bugs, "blockedItems": blocked, "items": items, "partialAccess": partial, "requiresException": len(items) > 0, "previewToken": hex.EncodeToString(sum[:])}
}
func (r *Request) checkRequirementAcceptance(w, b Object, note string) string {
	if w.String("type") != "REQUIREMENT" || b.Text("toStatus") != "DONE" {
		return note
	}
	preview := r.requirementAcceptance(w)
	if preview.Bool("partialAccess") {
		workDenied("存在当前无权查看的子项，请由具有完整范围权限的成员验收")
	}
	supplied := b.Text("acceptanceToken")
	if (supplied != "" && supplied != preview.String("previewToken")) || (preview.Bool("requiresException") && supplied == "") {
		conflict("STALE_ACCEPTANCE_PREVIEW", "请重新查看子任务和 BUG 的最新情况后验收")
	}
	if preview.Bool("requiresException") {
		reason := required(b.Text("acceptanceExceptionReason"), 2000, "仍有未完成或阻塞子项，请填写例外验收原因")
		note = fmt.Sprintf("例外验收：%s（未完成子项 %d，未关闭 BUG %d，阻塞 %d）。\n\n%s", reason, preview.Int("unfinishedItems"), preview.Int("openBugs"), preview.Int("blockedItems"), note)
	}
	return note
}
