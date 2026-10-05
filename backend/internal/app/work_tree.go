package app

// Build a forest only from visible objects. Matching descendants retain visible
// ancestors as context; those ancestors are not selected by a filtered batch.
func workTree(visible Rows, matched map[string]bool, editable map[string]bool, page, size int) Object {
	byID, parent := map[string]Object{}, map[string]string{}
	for _, w := range visible {
		byID[w.String("id")] = w
	}
	for _, w := range visible {
		wid, pid := w.String("id"), w.String("parent_id")
		if pid != wid && byID[pid] != nil {
			parent[wid] = pid
		}
	}
	// Old or imported data must not create recursive JSON or lose a whole branch.
	visited := map[string]bool{}
	for _, w := range visible {
		seen := map[string]bool{}
		for current := w.String("id"); current != "" && !visited[current]; current = parent[current] {
			if seen[current] {
				delete(parent, current)
				break
			}
			seen[current] = true
		}
		for wid := range seen {
			visited[wid] = true
		}
	}
	included := map[string]bool{}
	matchedTotal := 0
	for wid, matches := range matched {
		if !matches || byID[wid] == nil {
			continue
		}
		matchedTotal++
		for current := wid; current != "" && !included[current]; current = parent[current] {
			if byID[current] == nil {
				break
			}
			included[current] = true
		}
	}
	nodes := map[string]Object{}
	for _, w := range visible {
		wid := w.String("id")
		if !included[wid] {
			continue
		}
		view := workSummary(w)
		view["parentId"] = nullable(parent[wid])
		view["matchesFilter"], view["canEdit"] = matched[wid], editable[wid]
		view["children"] = Rows{}
		nodes[wid] = view
	}
	roots := Rows{}
	for _, w := range visible {
		wid := w.String("id")
		node := nodes[wid]
		if node == nil {
			continue
		}
		if p := nodes[parent[wid]]; p != nil {
			p["children"] = append(p["children"].(Rows), node)
		} else {
			roots = append(roots, node)
		}
	}
	start := (page - 1) * size
	if start > len(roots) {
		start = len(roots)
	}
	end := start + size
	if end > len(roots) {
		end = len(roots)
	}
	result := paged(roots[start:end], int64(len(roots)), page, size)
	result["matchedTotal"] = matchedTotal
	return result
}

func (r *Request) workTreePage() Object {
	project := r.Params["projectId"]
	p := r.project(project)
	q, args := workVisibility, []any{r.actor(), r.actor(), project}
	if values := r.HTTP.URL.Query(); values.Has("subsystemId") {
		subsystem := values.Get("subsystemId")
		r.scope(project, subsystem, false)
		if subsystem == "" {
			q += " AND w.subsystem_id IS NULL"
		} else {
			q += " AND w.subsystem_id=?"
			args = append(args, subsystem)
		}
	}
	q, args = r.filterWork(q, args)
	matched := map[string]bool{}
	for _, w := range r.query("SELECT w.id"+q, args...) {
		matched[w.String("id")] = true
	}
	visible := r.visibleWork(project)
	editable, roles := map[string]bool{}, r.roles(project, r.actor())
	for _, w := range visible {
		editable[w.String("id")] = p.String("status") != "ARCHIVED" && !contains(terminal, w.String("status")) && canEditWork(r.actor(), w, roles)
	}
	page, size := r.page()
	return workTree(visible, matched, editable, page, size)
}
