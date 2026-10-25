package app

import "strings"

func bugEvidenceRequired(status string) (bool, bool) {
	return contains([]string{"VERIFYING", "READY_TO_DEPLOY", "CLOSED"}, status), contains([]string{"READY_TO_DEPLOY", "CLOSED"}, status)
}
func bugEvidenceMissing(w Object) bool {
	fix, verify := bugEvidenceRequired(w.String("status"))
	return w.String("type") == "BUG" && ((fix && (strings.TrimSpace(w.String("fix_summary")) == "" || strings.TrimSpace(w.String("fix_version")) == "")) || (verify && strings.TrimSpace(w.String("verification_note")) == ""))
}
func (r *Request) canSupplementBugEvidence(w Object) bool {
	if !bugEvidenceMissing(w) || r.project(w.String("project_id")).String("status") == "ARCHIVED" {
		return false
	}
	return canEditWork(r.actor(), w, r.roles(w.String("project_id"), r.actor())) || r.actor() == w.String("reviewer_id") || contains(r.roles(w.String("project_id"), r.actor()), "TEST")
}
func initialBugEvidence(w, b Object, status string) {
	fix, verify := bugEvidenceRequired(status)
	if fix {
		w["fix_summary"] = required(b.Text("fixSummary"), 10000, "录入待测试、待部署或已关闭 BUG 时，请填写真实修复说明")
		w["fix_version"] = required(b.Text("fixVersion"), 64, "请填写可核验的历史修复版本")
	}
	if verify {
		w["verification_note"] = required(b.Text("verificationNote"), 10000, "录入待部署或已关闭 BUG 时，请填写真实测试回归记录")
	}
}
func (r *Request) supplementBugEvidence() Object {
	w := r.workRow(r.Params["projectId"], r.Params["itemId"], true)
	b := r.body()
	revision(w, b.Integer("revision", 0, 1<<62), "STALE_WORK_ITEM", "工作项已变化，请刷新后重试")
	if !r.canSupplementBugEvidence(w) {
		workDenied("无权补录，或此 BUG 的所需证据已经完整")
	}
	reason := required(b.Text("evidenceSource"), 2000, "请说明补录依据，例如历史测试记录或发布记录")
	after := Object{}
	for key, value := range w {
		after[key] = value
	}
	for input, column := range map[string]string{"fixSummary": "fix_summary", "fixVersion": "fix_version", "verificationNote": "verification_note"} {
		limit := 10000
		if input == "fixVersion" {
			limit = 64
		}
		value := trim(b.Text(input), limit)
		if strings.TrimSpace(w.String(column)) != "" {
			if value != "" && value != strings.TrimSpace(w.String(column)) {
				conflict("BUG_EVIDENCE_IMMUTABLE", "补录不能覆盖已有证据，请保留原记录")
			}
		} else {
			after[column] = value
		}
	}
	fields := Object{"fixSummary": after.String("fix_summary"), "fixVersion": after.String("fix_version"), "verificationNote": after.String("verification_note")}
	initialBugEvidence(after, fields, w.String("status"))
	for _, column := range []string{"fix_summary", "fix_version", "verification_note"} {
		if strings.TrimSpace(w.String(column)) != "" {
			after[column] = w[column]
		}
	}
	r.exec("UPDATE ts_work_item SET fix_summary=?,fix_version=?,verification_note=?,revision=revision+1,updated_at=? WHERE id=?", after["fix_summary"], after["fix_version"], after["verification_note"], now(), w["id"])
	event := r.workEvent(w, "BUG_EVIDENCE_SUPPLEMENTED", w.String("status"), w.String("status"), "历史证据补录依据："+reason)
	r.notifyWork(w, w.String("owner_id"), "STATUS", event)
	r.notifyWork(w, w.String("reporter_id"), "STATUS", event)
	return r.workDetail(r.workRow(w.String("project_id"), w.String("id"), false))
}
