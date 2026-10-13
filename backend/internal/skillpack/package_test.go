package skillpack

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func testFiles() Files {
	return Files{"SKILL.md": "---\nname: task-brief\ndescription: 整理真实任务\nlicense: MIT\nmetadata:\n  author: team\n---\n\n先读取项目，再预览并确认。\n", "assets/output.schema.json": `{"type":"object","required":["title"],"properties":{"title":{"type":"string","minLength":6}}}`}
}
func TestSkillPortableRoundTrip(t *testing.T) {
	files := testFiles()
	meta, err := Validate(files)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Name != "task-brief" || meta.Frontmatter["license"] != "MIT" || !strings.Contains(meta.Body, "预览") {
		t.Fatal("metadata or body lost")
	}
	data, err := Zip(meta.Name, files)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := Unzip(data)
	if err != nil {
		t.Fatal(err)
	}
	if Hash(restored) != Hash(files) {
		t.Fatal("round trip changed bundle")
	}
	resolved, err := ResolveSchema(files["assets/output.schema.json"])
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Validate(map[string]any{"title": "任务"}) == nil {
		t.Fatal("short title accepted")
	}
	if err := resolved.Validate(map[string]any{"title": "完整的任务标题"}); err != nil {
		t.Fatal(err)
	}
}
func TestSkillRejectsUnsafeAndInvalidBundles(t *testing.T) {
	for _, name := range []string{"../escape", "/absolute", "a/../../outside", "a\\b", "a//b", ".", "x:y", "file\nname"} {
		t.Run(name, func(t *testing.T) {
			files := testFiles()
			files[name] = "text"
			if _, err := Validate(files); err == nil {
				t.Fatal("unsafe path accepted")
			}
		})
	}
	for _, text := range []string{"# no frontmatter", "---\nname: UpperCase\ndescription: test\n---\nbody", "---\nname: task-brief\ndescription: test\n---\n", "---\nname: task-brief\n---\nbody"} {
		files := testFiles()
		files["SKILL.md"] = text
		if _, err := Validate(files); err == nil {
			t.Fatal("invalid Skill accepted")
		}
	}
	files := testFiles()
	files["assets/large.txt"] = strings.Repeat("a", MaxBytes)
	if _, err := Validate(files); err == nil {
		t.Fatal("oversized bundle accepted")
	}
	for _, schema := range []string{`{"$ref":"https://example.invalid/schema"}`, `{"$ref":"#"}`, `{"properties":{"x":{"$dynamicRef":"#x"}}}`, `{"type":"invalid"}`, `{broken}`} {
		if _, err := ResolveSchema(schema); err == nil {
			t.Fatalf("invalid or recursive schema accepted: %s", schema)
		}
	}
}
func TestSkillZipRejectsTraversalDuplicatesAndBomb(t *testing.T) {
	for _, names := range [][]string{{"../SKILL.md"}, {"task/SKILL.md", "task/SKILL.md"}, {"task/SKILL.md", "other/private.txt"}, {"SKILL.md", "large.txt"}} {
		var out bytes.Buffer
		w := zip.NewWriter(&out)
		for _, name := range names {
			f, _ := w.Create(name)
			content := testFiles()["SKILL.md"]
			if name == "large.txt" {
				content = strings.Repeat("a", MaxBytes+1)
			}
			f.Write([]byte(content))
		}
		w.Close()
		if _, err := Unzip(out.Bytes()); err == nil {
			t.Fatalf("unsafe zip accepted: %v", names)
		}
	}
}
