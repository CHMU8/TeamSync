package app

import "sort"

type workSelection struct {
	ID       string
	Revision int64
}

func batchWorkSelection(body Object) []workSelection {
	values, ok := body["items"].([]any)
	if !ok || len(values) == 0 || len(values) > 100 {
		invalid("INVALID_BATCH_SIZE", "每次请选择 1 至 100 个工作项")
	}
	items, seen := []workSelection{}, map[string]bool{}
	for _, value := range values {
		row, ok := value.(map[string]any)
		if !ok {
			invalid("INVALID_BATCH_ITEMS", "工作项列表格式不正确")
		}
		item := Object(row)
		itemID := required(item.Text("id"), 36, "请选择工作项")
		if seen[itemID] {
			invalid("DUPLICATE_BATCH_ITEM", "请勿重复选择同一工作项")
		}
		seen[itemID] = true
		items = append(items, workSelection{itemID, item.Integer("revision", 0, 1<<62)})
	}
	// Use one lock order for every batch, including release membership changes.
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

func (r *Request) batchWork(preview bool) Object {
	b := r.body()
	items := batchWorkSelection(b)
	raw, ok := b["changes"].(map[string]any)
	if !ok || len(raw) == 0 {
		invalid("BATCH_CHANGES_REQUIRED", "请选择需要修改的字段")
	}
	changes := Object(raw)
	for field := range changes {
		if !contains([]string{"ownerId", "targetDate", "targetVersion"}, field) {
			invalid("BATCH_FIELD_INVALID", "批量修改仅支持负责人、目标日期和目标版本")
		}
		changes.Text(field)
	}
	project := r.Params["projectId"]
	type prepared struct {
		before, after Object
		changed       bool
	}
	rows := []prepared{}
	out := Rows{}
	for _, selection := range items {
		w := r.workRow(project, selection.ID, true)
		input := selected(w, workFields...)
		input["collaboratorIds"] = r.strings("SELECT user_id FROM ts_work_collaborator WHERE item_id=? ORDER BY user_id", selection.ID)
		input["revision"] = selection.Revision
		for field, value := range changes {
			input[field] = value
		}
		before, after := r.prepareWorkUpdate(project, selection.ID, input)
		changed := false
		for _, field := range []string{"owner_id", "target_date", "target_version"} {
			if before.String(field) != after.String(field) {
				changed = true
			}
		}
		rows = append(rows, prepared{before, after, changed})
		out = append(out, Object{"id": w["id"], "itemKey": w["item_key"], "title": w["title"], "revision": w["revision"], "changed": changed, "before": selected(before, "owner_id", "target_date", "target_version"), "after": selected(after, "owner_id", "target_date", "target_version")})
	}
	updated := 0
	for _, row := range rows {
		if row.changed {
			updated++
			if !preview {
				r.writeWorkUpdate(row.before, row.after)
			}
		}
	}
	return Object{"items": out, "updated": updated, "preview": preview}
}
