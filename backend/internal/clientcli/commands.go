package clientcli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/CHMU8/TeamSync/backend/internal/skillpack"
	"github.com/google/uuid"
)

func Run(args []string, out io.Writer) error {
	if len(args) < 2 || args[1] == "help" || args[1] == "--help" {
		fmt.Fprintln(out, "teamsync skill list|get|install|publish；teamsync work validate|preview|apply|comment|link-code|unlink-code；teamsync code mappings|resolve|find\n连接使用 TEAMSYNC_URL 与 TEAMSYNC_AI_TOKEN，令牌不写入参数或 Skill。\ninstall 需要 --dir；publish 需要 --dir --title --type --version。\nwork 需要 --file；apply 另需 --preview-hash --request-key --yes。\ncode mappings 需要 --project；find 需要 --sha；resolve 需要 --file 与固定 requestKey。评论与关联命令同样通过 --file 传入 projectId、itemId 和 requestKey，codeReferences 可选。")
		return nil
	}
	c, err := fromEnvironment()
	if err != nil {
		return err
	}
	if args[0] == "skill" {
		return runSkill(c, args[1:], out)
	}
	if args[0] == "work" {
		return runWork(c, args[1:], out)
	}
	if args[0] == "code" {
		return runCode(c, args[1:], out)
	}
	return fmt.Errorf("未知业务命令")
}
func printJSON(out io.Writer, data any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	return encoder.Encode(data)
}
func idPath(value string) (string, error) {
	if _, err := uuid.Parse(value); err != nil {
		return "", fmt.Errorf("请提供列表或项目配置返回的真实 ID")
	}
	return url.PathEscape(value), nil
}

func runSkill(c *Client, args []string, out io.Writer) error {
	action := args[0]
	flags := flag.NewFlagSet("skill "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	directory := flags.String("dir", "", "Skill 目录或安装根目录")
	title := flags.String("title", "", "名称")
	kind := flags.String("type", "TASK", "TASK、REQUIREMENT、BUG")
	visibility := flags.String("visibility", "PRIVATE", "PRIVATE、PROJECT、INSTANCE")
	project := flags.String("project", "", "项目 ID")
	version := flags.String("version", "", "发布版本")
	sid := flags.String("skill", "", "更新现有 Skill ID")
	scope := flags.String("scope", "all", "列表范围")
	q := flags.String("q", "", "关键词")
	position := ""
	rest := args[1:]
	if len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
		position, rest = rest[0], rest[1:]
	}
	if err := flags.Parse(rest); err != nil || flags.NArg() != 0 {
		return fmt.Errorf("Skill 参数不正确；使用 teamsync skill help 查看说明")
	}
	switch action {
	case "list":
		data, err := c.Request("GET", "/skills?"+url.Values{"scope": {*scope}, "q": {*q}, "size": {"100"}}.Encode(), nil, "")
		if err != nil {
			return err
		}
		return printJSON(out, data)
	case "get", "install":
		vid, err := idPath(position)
		if err != nil {
			return err
		}
		data, err := c.Request("GET", "/skill-versions/"+vid, nil, "")
		if err != nil {
			return err
		}
		if action == "get" {
			return printJSON(out, data)
		}
		if *directory == "" {
			return fmt.Errorf("install 需要 --dir 指定安装根目录")
		}
		v, ok := data["version"].(map[string]any)
		if !ok {
			return fmt.Errorf("版本响应不正确")
		}
		if v["withdrawn"] == true {
			return fmt.Errorf("此版本已下架，未安装")
		}
		encoded, _ := json.Marshal(v["files"])
		var files skillpack.Files
		if json.Unmarshal(encoded, &files) != nil {
			return fmt.Errorf("Skill 文件响应不正确")
		}
		meta, err := skillpack.Validate(files)
		if err != nil {
			return err
		}
		if skillpack.Hash(files) != v["contentHash"] {
			return fmt.Errorf("Skill 内容指纹不一致，未安装")
		}
		if err := installFiles(*directory, meta.Name, files); err != nil {
			return err
		}
		return printJSON(out, map[string]any{"directory": filepath.Join(*directory, meta.Name), "versionId": position, "versionLabel": v["versionLabel"], "contentHash": v["contentHash"]})
	case "publish":
		if *directory == "" || *title == "" || *version == "" {
			return fmt.Errorf("publish 需要 --dir、--title 和 --version")
		}
		files, err := readDirectory(*directory)
		if err != nil {
			return err
		}
		meta, err := skillpack.Validate(files)
		if err != nil {
			return err
		}
		body := map[string]any{"slug": meta.Name, "title": *title, "workType": *kind, "visibility": *visibility, "files": files}
		if *project != "" {
			body["projectId"] = *project
		}
		path, method := "/skills", "POST"
		if *sid != "" {
			skillID, err := idPath(*sid)
			if err != nil {
				return err
			}
			current, err := c.Request("GET", "/skills/"+skillID, nil, "")
			if err != nil {
				return err
			}
			skill, ok := current["skill"].(map[string]any)
			if !ok || skill["canEdit"] != true {
				return fmt.Errorf("只能发布自己有权编辑的 Skill")
			}
			body["revision"] = skill["revision"]
			path, method = "/skills/"+skillID, "PUT"
		}
		draft, err := c.Request(method, path, body, uuid.NewString())
		if err != nil {
			return err
		}
		skill, ok := draft["skill"].(map[string]any)
		if !ok {
			return fmt.Errorf("草稿响应不正确")
		}
		published, err := c.Request("POST", "/skills/"+fmt.Sprint(skill["id"])+"/versions", map[string]any{"revision": skill["revision"], "versionLabel": *version, "releaseNotes": "通过业务 CLI 发布"}, uuid.NewString())
		if err != nil {
			return fmt.Errorf("草稿已保存为 %s；版本未确认发布：%w", skill["id"], err)
		}
		return printJSON(out, published)
	default:
		return fmt.Errorf("支持 skill list、get、install、publish")
	}
}

func readDirectory(directory string) (skillpack.Files, error) {
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("请选择普通 Skill 目录，不接受符号链接")
	}
	files := skillpack.Files{}
	total := int64(0)
	err = filepath.WalkDir(directory, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("Skill 包含符号链接，未读取")
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("Skill 只接受普通文本文件")
		}
		total += info.Size()
		if total > skillpack.MaxBytes || len(files) >= skillpack.MaxFiles {
			return fmt.Errorf("Skill 超过大小或文件数量限制")
		}
		rel, err := filepath.Rel(directory, name)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = string(content)
		return nil
	})
	return files, err
}

func installFiles(directory, name string, files skillpack.Files) error {
	if !skillpack.ValidName(name) {
		return fmt.Errorf("Skill 名称不正确")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	target := filepath.Join(directory, name)
	if _, err := os.Lstat(target); err == nil || !os.IsNotExist(err) {
		return fmt.Errorf("目标 Skill 已存在，未覆盖；请选择其他安装目录")
	}
	temp, err := os.MkdirTemp(directory, ".teamsync-skill-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	for file, content := range files {
		if !skillpack.ValidPath(file) {
			return fmt.Errorf("文件路径不正确")
		}
		path := filepath.Join(temp, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			return err
		}
	}
	// A second check prevents accidentally replacing a concurrently installed bundle.
	if _, err := os.Lstat(target); err == nil || !os.IsNotExist(err) {
		return fmt.Errorf("目标目录已出现，未覆盖")
	}
	return os.Rename(temp, target)
}

func runWork(c *Client, args []string, out io.Writer) error {
	action := args[0]
	if action == "comment" || action == "link-code" || action == "unlink-code" {
		return runCodeWrite(c, action, args[1:], out)
	}
	if action != "validate" && action != "preview" && action != "apply" {
		return fmt.Errorf("支持 work validate、preview、apply")
	}
	flags := flag.NewFlagSet("work "+action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	file := flags.String("file", "", "候选 JSON 文件")
	preview := flags.String("preview-hash", "", "previewHash")
	key := flags.String("request-key", "", "幂等编号")
	yes := flags.Bool("yes", false, "确认提交")
	output := flags.String("out", "", "另存响应到新文件")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *file == "" {
		return fmt.Errorf("work 需要 --file 指定候选 JSON 文件")
	}
	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(f, 1<<20+1))
	f.Close()
	if err != nil || len(data) > 1<<20 {
		return fmt.Errorf("候选文件不能超过 1 MiB")
	}
	var body map[string]any
	if json.Unmarshal(data, &body) != nil || body == nil {
		return fmt.Errorf("候选文件应为 JSON 对象")
	}
	pid, err := idPath(fmt.Sprint(body["projectId"]))
	if err != nil {
		return err
	}
	delete(body, "projectId")
	if action == "apply" {
		if !*yes {
			return fmt.Errorf("请先查看预览，确认后使用 --yes 提交")
		}
		if *preview != "" {
			body["previewHash"] = *preview
		}
		if *key != "" {
			body["requestKey"] = *key
		}
		if body["previewHash"] == nil || body["requestKey"] == nil {
			return fmt.Errorf("apply 需要 previewHash 和固定 requestKey；重试相同操作复用原编号")
		}
		*key = fmt.Sprint(body["requestKey"])
	} else {
		delete(body, "previewHash")
		delete(body, "requestKey")
	}
	result, err := c.Request("POST", "/projects/"+pid+"/work-items/"+action, body, *key)
	if err != nil {
		return err
	}
	if *output != "" {
		encoded, err := json.MarshalIndent(result, "", "  ")
		if err != nil {
			return err
		}
		f, err := os.OpenFile(*output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("响应另存失败，已有文件未覆盖；操作结果仍为：%v", result)
		}
		_, err = f.Write(append(encoded, '\n'))
		closeErr := f.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if err := printJSON(out, result); err != nil {
		return err
	}
	if action != "apply" && result["valid"] != true {
		return fmt.Errorf("候选内容未通过校验，未创建工作项")
	}
	return nil
}
