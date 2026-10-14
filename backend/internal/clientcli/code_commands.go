package clientcli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
)

func runCode(c *Client, args []string, out io.Writer) error {
	if args[0] == "resolve" {
		return runCodeWrite(c, "resolve", args[1:], out)
	}
	flags := flag.NewFlagSet("code "+args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	project := flags.String("project", "", "项目 ID")
	sha := flags.String("sha", "", "真实提交 SHA")
	if flags.Parse(args[1:]) != nil || flags.NArg() != 0 {
		return fmt.Errorf("代码查询参数不正确")
	}
	path := ""
	switch args[0] {
	case "mappings":
		pid, err := idPath(*project)
		if err != nil {
			return err
		}
		path = "/projects/" + pid + "/code-settings"
	case "find":
		if *sha == "" {
			return fmt.Errorf("code find 需要 --sha")
		}
		path = "/code/search?sha=" + url.QueryEscape(*sha)
	default:
		return fmt.Errorf("支持 code mappings、resolve、find")
	}
	data, err := c.Request("GET", path, nil, "")
	if err != nil {
		return err
	}
	return printJSON(out, data)
}

// Explicit JSON inputs keep commit IDs and comment contents auditable, and avoid
// guessing a Git branch, work item or latest comment from the local directory.
func runCodeWrite(c *Client, action string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet(action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	file := flags.String("file", "", "JSON 文件")
	key := flags.String("request-key", "", "本次操作的固定幂等编号")
	if flags.Parse(args) != nil || flags.NArg() != 0 || *file == "" {
		return fmt.Errorf("此命令需要 --file 指定 JSON 输入")
	}
	f, err := os.Open(*file)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return fmt.Errorf("输入文件不能超过 1 MiB")
	}
	var body map[string]any
	if json.Unmarshal(data, &body) != nil || body == nil {
		return fmt.Errorf("输入文件应为 JSON 对象")
	}
	pid, err := idPath(fmt.Sprint(body["projectId"]))
	if err != nil {
		return err
	}
	delete(body, "projectId")
	if *key != "" {
		body["requestKey"] = *key
	}
	requestKey, ok := body["requestKey"].(string)
	if !ok || requestKey == "" {
		return fmt.Errorf("需要 requestKey 或 --request-key；相同操作重试时复用原编号")
	}
	path := "/projects/" + pid + "/code/resolve"
	if action != "resolve" {
		item, err := idPath(fmt.Sprint(body["itemId"]))
		if err != nil {
			return err
		}
		delete(body, "itemId")
		path = "/projects/" + pid + "/work-items/" + item
		switch action {
		case "comment":
			path += "/comments"
		case "link-code":
			path += "/code-references"
		case "unlink-code":
			rid, err := idPath(fmt.Sprint(body["referenceId"]))
			if err != nil {
				return err
			}
			delete(body, "referenceId")
			path += "/code-references/" + rid + "/unlink"
		default:
			return fmt.Errorf("未知代码关联命令")
		}
	}
	result, err := c.Request("POST", path, body, requestKey)
	if err != nil {
		return err
	}
	return printJSON(out, result)
}
