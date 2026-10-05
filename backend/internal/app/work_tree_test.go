package app

import (
	"encoding/json"
	"testing"
)

func TestWorkTreeRetainsAncestorsWithoutUnmatchedSiblings(t *testing.T) {
	visible := Rows{Object{"id": "bug", "parent_id": "task", "type": "BUG"}, Object{"id": "task", "parent_id": "req", "type": "TASK"}, Object{"id": "sibling", "parent_id": "req"}, Object{"id": "req", "type": "REQUIREMENT"}}
	result := workTree(visible, map[string]bool{"bug": true, "hidden": true}, map[string]bool{"req": true, "bug": true}, 1, 20)
	roots := result["items"].(Rows)
	if result.Int("total") != 1 || result.Int("matchedTotal") != 1 || len(roots) != 1 || roots[0].Bool("matchesFilter") {
		t.Fatal("filter did not preserve ancestor context", result)
	}
	children := roots[0]["children"].(Rows)
	if len(children) != 1 || children[0].String("id") != "task" || children[0].Bool("matchesFilter") {
		t.Fatal("unmatched sibling appeared", children)
	}
	bug := children[0]["children"].(Rows)[0]
	if bug.String("id") != "bug" || !bug.Bool("matchesFilter") || !bug.Bool("canEdit") {
		t.Fatal("matching descendant was lost", bug)
	}
}

func TestWorkTreePaginatesRootsAndSanitizesHiddenParentsAndCycles(t *testing.T) {
	visible := Rows{Object{"id": "child", "parent_id": "first"}, Object{"id": "first"}, Object{"id": "orphan", "parent_id": "hidden"}, Object{"id": "a", "parent_id": "b"}, Object{"id": "b", "parent_id": "a"}, Object{"id": "self", "parent_id": "self"}}
	matched := map[string]bool{}
	for _, w := range visible {
		matched[w.String("id")] = true
	}
	first := workTree(visible, matched, nil, 1, 1)
	if first.Int("total") != 4 || first.Int("matchedTotal") != 6 || len(first["items"].(Rows)[0]["children"].(Rows)) != 1 {
		t.Fatal("family was split across pages", first)
	}
	second := workTree(visible, matched, nil, 2, 1)["items"].(Rows)[0]
	if second.String("id") != "orphan" || second["parentId"] != nil {
		t.Fatal("hidden parent leaked", second)
	}
	if _, err := json.Marshal(workTree(visible, matched, nil, 1, 20)); err != nil {
		t.Fatal("cycle produced recursive JSON", err)
	}
	if len(workTree(visible, matched, nil, 99, 1)["items"].(Rows)) != 0 {
		t.Fatal("out of range page not empty")
	}
}
