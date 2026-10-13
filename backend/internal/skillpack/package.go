// Package skillpack validates portable, text-only Agent Skills bundles.
// Validation never executes scripts or fetches remote schema references.
package skillpack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"gopkg.in/yaml.v3"
)

const MaxBytes = 768 * 1024
const MaxFiles = 32

type Files map[string]string
type Metadata struct {
	Name        string         `yaml:"name" json:"name"`
	Description string         `yaml:"description" json:"description"`
	Frontmatter map[string]any `yaml:"-" json:"frontmatter"`
	Body        string         `yaml:"-" json:"body"`
}

var namePattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

func ValidName(s string) bool { return len(s) <= 64 && namePattern.MatchString(s) }
func ValidPath(s string) bool {
	return s != "" && len(s) <= 160 && !strings.ContainsAny(s, "\\\x00\r\n") && !strings.HasPrefix(s, "/") && path.Clean(s) == s && s != "." && s != ".." && !strings.HasPrefix(s, "../") && !strings.Contains(s, ":")
}

func Validate(files Files) (Metadata, error) {
	var meta Metadata
	if len(files) == 0 || len(files) > MaxFiles {
		return meta, fmt.Errorf("Skill 需要 1—32 个 UTF-8 文本文件")
	}
	total := 0
	for name, content := range files {
		if !ValidPath(name) || !utf8.ValidString(content) || strings.ContainsRune(content, 0) {
			return meta, fmt.Errorf("文件路径或 UTF-8 内容不正确：%s", name)
		}
		total += len(content)
	}
	if total > MaxBytes {
		return meta, fmt.Errorf("Skill 文本总大小不能超过 768 KiB")
	}
	text := strings.ReplaceAll(files["SKILL.md"], "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return meta, fmt.Errorf("SKILL.md 需要 YAML 元数据和 Markdown 正文")
	}
	end := strings.Index(text[4:], "\n---\n")
	if end < 0 {
		return meta, fmt.Errorf("SKILL.md 元数据结束标记缺失")
	}
	if err := yaml.Unmarshal([]byte(text[4:4+end]), &meta); err != nil {
		return meta, fmt.Errorf("SKILL.md 元数据格式不正确")
	}
	if err := yaml.Unmarshal([]byte(text[4:4+end]), &meta.Frontmatter); err != nil {
		return meta, fmt.Errorf("Skill 元数据需要字符串字段名")
	}
	if _, err := json.Marshal(meta.Frontmatter); err != nil {
		return meta, fmt.Errorf("Skill 元数据包含不支持的字段类型")
	}
	meta.Body = text[4+end+5:]
	if !ValidName(meta.Name) || strings.TrimSpace(meta.Description) == "" || len([]rune(meta.Description)) > 1024 {
		return meta, fmt.Errorf("name 应为不超过 64 字符的小写英文、数字和连字符；description 必填且最多 1024 字符")
	}
	if strings.TrimSpace(text[4+end+5:]) == "" {
		return meta, fmt.Errorf("请填写 Skill 执行步骤")
	}
	if len(files["assets/output.schema.json"]) > 0 {
		if _, err := ResolveSchema(files["assets/output.schema.json"]); err != nil {
			return meta, err
		}
	}
	return meta, nil
}

func ResolveSchema(text string) (*jsonschema.Resolved, error) {
	var data any
	if err := json.Unmarshal([]byte(text), &data); err != nil {
		return nil, fmt.Errorf("输出 Schema 不是有效 JSON")
	}
	nodes := 0
	var check func(any, int) error
	check = func(v any, depth int) error {
		nodes++
		if depth > 24 || nodes > 2000 {
			return fmt.Errorf("输出 Schema 超过复杂度限制")
		}
		switch x := v.(type) {
		case map[string]any:
			for _, value := range x {
				if err := check(value, depth+1); err != nil {
					return err
				}
			}
		case []any:
			for _, value := range x {
				if err := check(value, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := check(data, 0); err != nil {
		return nil, err
	}
	if err := validateSchemaDefinition(data); err != nil {
		return nil, err
	}
	var schema jsonschema.Schema
	if err := json.Unmarshal([]byte(text), &schema); err != nil {
		return nil, fmt.Errorf("输出 Schema 格式不正确：%v", err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		return nil, fmt.Errorf("输出 Schema 定义不正确：%v", err)
	}
	return resolved, nil
}

// Reject misspelled/unsupported constraints instead of silently ignoring them.
// In particular this library treats format/content annotations as non-assertive.
func validateSchemaDefinition(value any) error {
	if _, ok := value.(bool); ok {
		return nil
	}
	m, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("Schema 应为对象或布尔值")
	}
	allowed := strings.Fields("$schema $comment title description default examples deprecated readOnly writeOnly type enum const multipleOf minimum maximum exclusiveMinimum exclusiveMaximum minLength maxLength pattern items prefixItems minItems maxItems additionalItems uniqueItems contains minContains maxContains unevaluatedItems minProperties maxProperties required dependentRequired properties patternProperties additionalProperties propertyNames unevaluatedProperties allOf anyOf oneOf not if then else dependentSchemas $defs definitions dependencies")
	known := map[string]bool{}
	for _, k := range allowed {
		known[k] = true
	}
	for key, v := range m {
		if key == "$ref" || key == "$dynamicRef" || key == "$id" {
			return fmt.Errorf("首期输出 Schema 请使用内联定义，不支持引用或远程加载")
		}
		if !known[key] {
			return fmt.Errorf("输出 Schema 不支持关键字 %s；请核对拼写，格式约束可使用 pattern", key)
		}
		switch key {
		case "$schema":
			if v != "https://json-schema.org/draft/2020-12/schema" && v != "http://json-schema.org/draft-07/schema#" && v != "https://json-schema.org/draft-07/schema#" {
				return fmt.Errorf("输出 Schema 支持 Draft 2020-12 或 Draft 7")
			}
		case "type":
			types := []any{v}
			if list, ok := v.([]any); ok {
				types = list
			}
			if len(types) == 0 {
				return fmt.Errorf("Schema type 不能为空")
			}
			for _, kind := range types {
				if s, ok := kind.(string); !ok || !strings.Contains("|null|boolean|object|array|number|integer|string|", "|"+s+"|") {
					return fmt.Errorf("Schema type 不正确")
				}
			}
		case "minLength", "maxLength", "minItems", "maxItems", "minContains", "maxContains", "minProperties", "maxProperties":
			n, ok := v.(float64)
			if !ok || n < 0 || math.Trunc(n) != n {
				return fmt.Errorf("%s 应为非负整数", key)
			}
		case "multipleOf":
			n, ok := v.(float64)
			if !ok || n <= 0 {
				return fmt.Errorf("multipleOf 应为正数")
			}
		case "properties", "patternProperties", "dependentSchemas", "$defs", "definitions":
			children, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("%s 应为对象", key)
			}
			for _, child := range children {
				if err := validateSchemaDefinition(child); err != nil {
					return err
				}
			}
		case "items":
			if list, ok := v.([]any); ok {
				for _, child := range list {
					if err := validateSchemaDefinition(child); err != nil {
						return err
					}
				}
			} else if err := validateSchemaDefinition(v); err != nil {
				return err
			}
		case "prefixItems", "allOf", "anyOf", "oneOf":
			list, ok := v.([]any)
			if !ok || (key != "prefixItems" && len(list) == 0) {
				return fmt.Errorf("%s 应为 Schema 数组", key)
			}
			for _, child := range list {
				if err := validateSchemaDefinition(child); err != nil {
					return err
				}
			}
		case "additionalItems", "contains", "unevaluatedItems", "additionalProperties", "propertyNames", "unevaluatedProperties", "not", "if", "then", "else":
			if err := validateSchemaDefinition(v); err != nil {
				return err
			}
		case "dependencies":
			children, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("dependencies 应为对象")
			}
			for _, child := range children {
				if _, ok := child.([]any); !ok {
					if err := validateSchemaDefinition(child); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func Hash(files Files) string {
	encoded, _ := json.Marshal(files)
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

func Zip(name string, files Files) ([]byte, error) {
	if _, err := Validate(files); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	keys := []string{}
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		f, err := w.Create(name + "/" + k)
		if err != nil {
			return nil, err
		}
		if _, err = io.WriteString(f, files[k]); err != nil {
			return nil, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func Unzip(data []byte) (Files, error) {
	if len(data) > MaxBytes+65536 {
		return nil, fmt.Errorf("Skill ZIP 超过大小限制")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("Skill ZIP 格式不正确")
	}
	files := Files{}
	root := ""
	for _, f := range z.File {
		if f.FileInfo().IsDir() {
			continue
		}
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) == 2 && parts[1] == "SKILL.md" {
			root = parts[0] + "/"
			break
		}
	}
	total := int64(0)
	for _, f := range z.File {
		if !ValidPath(strings.TrimSuffix(f.Name, "/")) || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return nil, fmt.Errorf("ZIP 包含不安全的路径")
		}
		if f.FileInfo().IsDir() {
			continue
		}
		name := f.Name
		if root != "" {
			if !strings.HasPrefix(name, root) {
				return nil, fmt.Errorf("ZIP 必须只有一个 Skill 根目录")
			}
			name = strings.TrimPrefix(name, root)
		}
		if _, exists := files[name]; exists {
			return nil, fmt.Errorf("ZIP 包含重复文件")
		}
		if len(files) >= MaxFiles || f.UncompressedSize64 > MaxBytes {
			return nil, fmt.Errorf("ZIP 超过文件数量或解压大小限制")
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
		r.Close()
		if err != nil {
			return nil, err
		}
		total += int64(len(content))
		if total > MaxBytes {
			return nil, fmt.Errorf("ZIP 解压文本总大小不能超过 768 KiB")
		}
		files[name] = string(content)
	}
	_, err = Validate(files)
	return files, err
}
