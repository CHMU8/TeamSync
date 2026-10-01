package app

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

func apiInvalid(message string) { invalid("OPENAPI_INVALID", message) }
func normalizeOpenAPI(source string) any {
	if strings.TrimSpace(source) == "" {
		return nil
	}
	if len(source) > 1048576 {
		apiInvalid("OpenAPI 契约不能超过 1 MiB")
	}
	var parsed any
	if strings.HasPrefix(strings.TrimLeft(source, " \n\r\t"), "{") {
		d := json.NewDecoder(strings.NewReader(source))
		d.UseNumber()
		if d.Decode(&parsed) != nil {
			apiInvalid("OpenAPI 文件不是有效的 JSON/YAML 契约")
		}
		var extra any
		if d.Decode(&extra) != io.EOF {
			apiInvalid("OpenAPI 文件不是有效的 JSON/YAML 契约")
		}
	} else {
		var node yaml.Node
		d := yaml.NewDecoder(strings.NewReader(source))
		if d.Decode(&node) != nil {
			apiInvalid("OpenAPI 文件不是有效的 JSON/YAML 契约")
		}
		var extra yaml.Node
		if d.Decode(&extra) != io.EOF {
			apiInvalid("OpenAPI 文件只能包含一个契约")
		}
		aliases := 0
		var inspect func(*yaml.Node, int)
		inspect = func(n *yaml.Node, depth int) {
			if depth > 40 {
				apiInvalid("OpenAPI 嵌套层级过深")
			}
			if n.Kind == yaml.AliasNode {
				aliases++
				if aliases > 20 {
					apiInvalid("OpenAPI 引用过多")
				}
				return
			}
			for _, child := range n.Content {
				inspect(child, depth+1)
			}
		}
		inspect(&node, 0)
		if node.Decode(&parsed) != nil {
			apiInvalid("OpenAPI 文件不是有效的 JSON/YAML 契约")
		}
		parsed = stringKeys(parsed)
	}
	root, ok := parsed.(map[string]any)
	if !ok {
		apiInvalid("OpenAPI 根节点必须是对象")
	}
	if !regexp.MustCompile(`^3\.[0-9]+\.[0-9]+$`).MatchString(stringValue(root["openapi"])) {
		apiInvalid("仅支持 OpenAPI 3.x 契约")
	}
	info, ok := root["info"].(map[string]any)
	if !ok || strings.TrimSpace(stringValue(info["title"])) == "" || strings.TrimSpace(stringValue(info["version"])) == "" {
		apiInvalid("OpenAPI info 需要 title 和 version")
	}
	paths, ok := root["paths"].(map[string]any)
	if !ok {
		apiInvalid("OpenAPI paths 必须是对象")
	}
	for path, value := range paths {
		if !strings.HasPrefix(path, "/") {
			apiInvalid("OpenAPI 路径必须以 / 开头")
		}
		item, ok := value.(map[string]any)
		if !ok {
			apiInvalid("OpenAPI 路径定义必须是对象")
		}
		for method, value := range item {
			if !contains([]string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}, method) {
				continue
			}
			op, ok := value.(map[string]any)
			if !ok {
				apiInvalid("每个接口方法都需要非空 responses")
			}
			res, ok := op["responses"].(map[string]any)
			if !ok || len(res) == 0 {
				apiInvalid("每个接口方法都需要非空 responses")
			}
		}
	}
	validateRefs(parsed, root, 0)
	out, err := json.Marshal(parsed)
	if err != nil {
		apiInvalid("OpenAPI 文件不是有效的 JSON/YAML 契约")
	}
	return string(out)
}
func stringValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}
func stringKeys(v any) any {
	switch x := v.(type) {
	case map[any]any:
		m := map[string]any{}
		for k, v := range x {
			key, ok := k.(string)
			if !ok {
				switch k.(type) {
				case int, int64, uint64, float64, bool:
					key = fmt.Sprint(k)
				default:
					apiInvalid("OpenAPI 对象的字段名称必须是文本")
				}
			}
			m[key] = stringKeys(v)
		}
		return m
	case map[string]any:
		for k, v := range x {
			x[k] = stringKeys(v)
		}
		return x
	case []any:
		for i, v := range x {
			x[i] = stringKeys(v)
		}
		return x
	default:
		return v
	}
}
func validateRefs(node any, root map[string]any, depth int) {
	if depth > 40 {
		apiInvalid("OpenAPI 嵌套层级过深")
	}
	switch n := node.(type) {
	case map[string]any:
		if ref, exists := n["$ref"]; exists {
			p := stringValue(ref)
			if !strings.HasPrefix(p, "#/") || len(p) > 500 {
				apiInvalid("仅支持契约内部的 $ref，不读取外部地址")
			}
			var target any = root
			for _, part := range strings.Split(p[2:], "/") {
				key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
				switch cur := target.(type) {
				case map[string]any:
					target = cur[key]
				case []any:
					i, err := strconv.Atoi(key)
					if err != nil || i < 0 || i >= len(cur) {
						target = nil
					} else {
						target = cur[i]
					}
				default:
					target = nil
				}
				if target == nil {
					apiInvalid("OpenAPI $ref 指向不存在的节点")
				}
			}
		}
		for _, value := range n {
			validateRefs(value, root, depth+1)
		}
	case []any:
		for _, value := range n {
			validateRefs(value, root, depth+1)
		}
	}
}
