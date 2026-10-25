package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"

	"github.com/shopspring/decimal"
)

func schedulePreviewToken(plan Object, draft, before, conflicts Rows) string {
	payload, err := json.Marshal(Object{"revision": plan.Int("draft_revision"), "publishedVersion": plan.Int("published_version"), "draft": allocationFingerprint(draft), "before": allocationFingerprint(before), "conflicts": conflicts})
	must(err)
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

func allocationChanges(before, draft Rows) Rows {
	key := func(row Object) string {
		return row.String("item_id") + ":" + row.String("user_id") + ":" + row.String("work_date")
	}
	old, next := map[string]Object{}, map[string]Object{}
	keys := map[string]bool{}
	for _, row := range before {
		old[key(row)] = row
		keys[key(row)] = true
	}
	for _, row := range draft {
		next[key(row)] = row
		keys[key(row)] = true
	}
	order := []string{}
	for k := range keys {
		order = append(order, k)
	}
	sort.Strings(order)
	out := Rows{}
	for _, k := range order {
		a, b := decimal.Zero, decimal.Zero
		row := old[k]
		if row != nil {
			a = *row.Decimal("hours")
		}
		if next[k] != nil {
			row = next[k]
			b = *row.Decimal("hours")
		}
		if a.Equal(b) {
			continue
		}
		kind := "CHANGED"
		if a.IsZero() {
			kind = "ADDED"
		} else if b.IsZero() {
			kind = "REMOVED"
		}
		out = append(out, Object{"itemId": row.String("item_id"), "userId": row.String("user_id"), "workDate": row.String("work_date"), "beforeHours": a, "afterHours": b, "kind": kind})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].String("workDate") < out[j].String("workDate") })
	return out
}

// Completed work may retain its already-published hours. New or changed
// allocations must still target unfinished work, and every entry keeps the
// current scope, member and leaf-task checks.
func (r *Request) validateScheduleDraft(project string, draft, before Rows) map[string]Object {
	key := func(row Object) string {
		return row.String("item_id") + ":" + row.String("user_id") + ":" + row.String("work_date")
	}
	published := map[string]decimal.Decimal{}
	work := map[string]Object{}
	for _, row := range before {
		published[key(row)] = *row.Decimal("hours")
	}
	for _, row := range append(append(Rows{}, before...), draft...) {
		item := row.String("item_id")
		if work[item] == nil {
			work[item] = r.workRow(project, item, false)
		}
	}
	for _, row := range draft {
		previous, exists := published[key(row)]
		retained := exists && previous.Equal(*row.Decimal("hours"))
		r.validateAllocationTarget(project, work[row.String("item_id")], row.String("user_id"), retained)
	}
	return work
}

func (r *Request) schedulePreview(project string) Object {
	r.planManager(project, false)
	plan := r.plan(project)
	if plan == nil {
		invalid("PLAN_EMPTY", "请先编制项目草案")
	}
	draft, before := r.allocations(project, false), r.allocations(project, true)
	work := r.validateScheduleDraft(project, draft, before)
	from, to := "", ""
	for _, row := range append(append(Rows{}, before...), draft...) {
		day := row.String("work_date")
		if from == "" || day < from {
			from = day
		}
		if to == "" || day > to {
			to = day
		}
	}
	changes := allocationChanges(before, draft)
	for _, row := range changes {
		w := work[row.String("itemId")]
		row["itemKey"], row["title"] = w.String("item_key"), w.String("title")
		row["userName"] = r.one("SELECT display_name FROM ts_user WHERE id=?", row.String("userId")).String("display_name")
	}
	conflicts := r.planConflicts(project, draft, r.scheduleSettings(false))
	return Object{"draftRevision": plan.Int("draft_revision"), "publishedVersion": plan.Int("published_version"), "dateFrom": from, "dateTo": to, "changes": changes, "conflicts": conflicts, "previewToken": schedulePreviewToken(plan, draft, before, conflicts)}
}
