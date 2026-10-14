package gitlab

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const MaxCommits = 200
const maxPages = 20
const maxResponse = 2 << 20

type APIError struct {
	Status     int
	RetryAfter int
}

func (e *APIError) Error() string {
	switch e.Status {
	case 401, 403:
		return "GitLab 连接没有读取此仓库的权限，请联系仓库管理员"
	case 404:
		return "GitLab 中找不到此仓库、提交或合并请求，或当前连接无权读取"
	case 429:
		return "GitLab 调用频率受限，后台会按服务端要求重试"
	default:
		return "GitLab 暂时不可用，请稍后重试"
	}
}

type Client struct {
	Base, ProjectID, Token string
	HTTP                   *http.Client
}
type Project struct {
	ID   int64  `json:"id"`
	Path string `json:"path_with_namespace"`
	Name string `json:"name"`
}
type Change struct {
	Kind             string   `json:"kind"`
	ExternalID       string   `json:"externalId"`
	SHA              string   `json:"sha"`
	Title            string   `json:"title"`
	Message          string   `json:"message"`
	AuthorName       string   `json:"authorName"`
	SourceTime       string   `json:"sourceTime"`
	SourceBranch     string   `json:"sourceBranch"`
	TargetBranch     string   `json:"targetBranch"`
	State            string   `json:"state"`
	Files            []string `json:"files"`
	WorkNumbers      []string `json:"workNumbers"`
	CommentIDs       []string `json:"commentIds"`
	MergeSHA         string   `json:"mergeSha,omitempty"`
	SquashSHA        string   `json:"squashSha,omitempty"`
	MessageTruncated bool     `json:"messageTruncated"`
}
type diff struct {
	Old string `json:"old_path"`
	New string `json:"new_path"`
}
type commit struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Message string `json:"message"`
	Author  string `json:"author_name"`
	Date    string `json:"committed_date"`
}

func New(base, projectID, token, allowlist string) (*Client, error) {
	canonical, err := BaseURL(base)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(allowlist) != "" && !Allowed(canonical, allowlist) {
		return nil, errors.New("此 GitLab 地址尚未由实例管理员允许接入")
	}
	if !(IsProjectID(projectID) || (validProjectPath(projectID) && strings.Contains(projectID, "/"))) || token == "" || len(token) > 4096 || strings.ContainsAny(token, "\r\n") {
		return nil, errors.New("GitLab 仓库编号或连接令牌不正确")
	}
	client := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if strings.TrimSpace(allowlist) == "" {
		client.Transport = selfServiceTransport
	}
	return &Client{Base: canonical, ProjectID: projectID, Token: token, HTTP: client}, nil
}
func (c *Client) get(ctx context.Context, suffix string, query url.Values, out any) (http.Header, error) {
	endpoint := c.Base + "/api/v4/projects/" + url.PathEscape(c.ProjectID) + suffix
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	r, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, errors.New("GitLab 请求地址不正确")
	}
	r.Header.Set("PRIVATE-TOKEN", c.Token)
	r.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(r)
	if err != nil {
		return nil, errors.New("无法连接 GitLab，请检查地址、网络和连接配置")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		delay, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return nil, &APIError{resp.StatusCode, delay}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse {
		return nil, errors.New("GitLab 响应过大或不完整，未登记部分结果")
	}
	if json.Unmarshal(data, out) != nil {
		return nil, errors.New("GitLab 返回了无法识别的数据")
	}
	return resp.Header, nil
}
func (c *Client) Project(ctx context.Context) (Project, error) {
	var p Project
	_, err := c.get(ctx, "", nil, &p)
	if err == nil && (p.ID <= 0 || !validProjectPath(p.Path) || (IsProjectID(c.ProjectID) && strconv.FormatInt(p.ID, 10) != c.ProjectID) || (!IsProjectID(c.ProjectID) && p.Path != c.ProjectID)) {
		err = errors.New("GitLab 仓库信息与配置不一致")
	}
	return p, err
}
func validProjectPath(value string) bool {
	if value == "" || len(value) > 512 || strings.ContainsAny(value, "\\\r\n?#") {
		return false
	}
	for _, part := range strings.Split(value, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}
func WebURL(base, projectPath, kind, external string) string {
	parts := strings.Split(projectPath, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	segment := "commit"
	if kind == "MR" {
		segment = "merge_requests"
	}
	return base + "/" + strings.Join(parts, "/") + "/-/" + segment + "/" + url.PathEscape(external)
}
func nextPage(h http.Header, page int, count int) (bool, error) {
	value := h.Get("X-Next-Page")
	if value == "" {
		if h.Get("X-Page") == "" && count == 100 {
			return true, nil
		}
		return false, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n != page+1 {
		return false, errors.New("GitLab 分页响应不正确")
	}
	return true, nil
}
func (c *Client) diffs(ctx context.Context, suffix string) ([]string, error) {
	seen := map[string]bool{}
	for page := 1; page <= maxPages; page++ {
		var values []diff
		h, err := c.get(ctx, suffix, url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}, &values)
		if err != nil {
			return nil, err
		}
		for _, d := range values {
			for _, file := range []string{d.Old, d.New} {
				if file != "" {
					if len(file) > 4096 || strings.ContainsAny(file, "\x00\r\n") {
						return nil, errors.New("GitLab 文件路径不正确")
					}
					seen[file] = true
				}
			}
		}
		more, err := nextPage(h, page, len(values))
		if err != nil {
			return nil, err
		}
		if !more {
			out := []string{}
			for file := range seen {
				out = append(out, file)
			}
			sort.Strings(out)
			return out, nil
		}
	}
	return nil, errors.New("这次代码变更包含过多文件，请缩小同步范围")
}
func truncate(text string, max int) (string, bool) {
	values := []rune(text)
	if len(values) > max {
		return string(values[:max]) + "…", true
	}
	return text, false
}
func (c *Client) Commit(ctx context.Context, reference string) (Change, error) {
	var v commit
	_, err := c.get(ctx, "/repository/commits/"+url.PathEscape(reference), nil, &v)
	if err != nil {
		return Change{}, err
	}
	if !IsSHA(v.ID) {
		return Change{}, errors.New("GitLab 未返回完整的提交 SHA")
	}
	files, err := c.diffs(ctx, "/repository/commits/"+v.ID+"/diff")
	if err != nil {
		return Change{}, err
	}
	message, shortened := truncate(v.Message, 20000)
	title, _ := truncate(v.Title, 500)
	author, _ := truncate(v.Author, 200)
	return Change{Kind: "COMMIT", ExternalID: strings.ToLower(v.ID), SHA: strings.ToLower(v.ID), Title: title, Message: message, AuthorName: author, SourceTime: v.Date, State: "PUSHED", Files: files, WorkNumbers: WorkNumbers(v.Message), CommentIDs: CommentIDs(v.Message), MessageTruncated: shortened}, nil
}
func (c *Client) Contains(ctx context.Context, sha, branch string) (bool, error) {
	for page := 1; page <= maxPages; page++ {
		var refs []struct {
			Name string `json:"name"`
		}
		h, err := c.get(ctx, "/repository/commits/"+sha+"/refs", url.Values{"type": {"branch"}, "per_page": {"100"}, "page": {strconv.Itoa(page)}}, &refs)
		if err != nil {
			return false, err
		}
		for _, ref := range refs {
			if ref.Name == branch {
				return true, nil
			}
		}
		more, err := nextPage(h, page, len(refs))
		if err != nil {
			return false, err
		}
		if !more {
			return false, nil
		}
	}
	return false, errors.New("提交所在分支过多，无法完整核对")
}
func (c *Client) MergeRequest(ctx context.Context, iid string) (Change, error) {
	var v struct {
		IID         int64  `json:"iid"`
		Title       string `json:"title"`
		Description string `json:"description"`
		SHA         string `json:"sha"`
		State       string `json:"state"`
		Updated     string `json:"updated_at"`
		Source      string `json:"source_branch"`
		Target      string `json:"target_branch"`
		Merge       string `json:"merge_commit_sha"`
		Squash      string `json:"squash_commit_sha"`
		Author      struct {
			Name string `json:"name"`
		} `json:"author"`
	}
	_, err := c.get(ctx, "/merge_requests/"+iid, nil, &v)
	if err != nil {
		return Change{}, err
	}
	if strconv.FormatInt(v.IID, 10) != iid || !ValidBranch(v.Target, false) {
		return Change{}, errors.New("GitLab 合并请求信息不正确")
	}
	files, err := c.diffs(ctx, "/merge_requests/"+iid+"/diffs")
	if e, ok := err.(*APIError); ok && e.Status == 404 {
		var fallback struct {
			Changes  []diff `json:"changes"`
			Overflow bool   `json:"overflow"`
		}
		_, err = c.get(ctx, "/merge_requests/"+iid+"/changes", nil, &fallback)
		if err == nil {
			if fallback.Overflow {
				return Change{}, errors.New("GitLab 未返回完整 MR 文件列表，未登记部分结果")
			}
			files = []string{}
			for _, f := range fallback.Changes {
				if f.Old != "" {
					files = append(files, f.Old)
				}
				if f.New != "" {
					files = append(files, f.New)
				}
			}
		}
	}
	if err != nil {
		return Change{}, err
	}
	text := v.Title + "\n" + v.Description
	for page := 1; page <= maxPages; page++ {
		var commits []commit
		h, err := c.get(ctx, "/merge_requests/"+iid+"/commits", url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}, &commits)
		if err != nil {
			return Change{}, err
		}
		for _, entry := range commits {
			text += "\n" + entry.Message
		}
		more, err := nextPage(h, page, len(commits))
		if err != nil {
			return Change{}, err
		}
		if !more {
			break
		}
		if page*100 >= MaxCommits {
			return Change{}, errors.New("MR 超过 200 个提交，请按提交号分批同步")
		}
	}
	message, shortened := truncate(v.Description, 20000)
	title, _ := truncate(v.Title, 500)
	author, _ := truncate(v.Author.Name, 200)
	return Change{Kind: "MR", ExternalID: iid, SHA: v.SHA, Title: title, Message: message, AuthorName: author, SourceTime: v.Updated, SourceBranch: v.Source, TargetBranch: v.Target, State: strings.ToUpper(v.State), Files: files, WorkNumbers: WorkNumbers(text), CommentIDs: CommentIDs(text), MergeSHA: v.Merge, SquashSHA: v.Squash, MessageTruncated: shortened}, nil
}
func (c *Client) Compare(ctx context.Context, before, after string, expected int) ([]string, error) {
	var result struct {
		Commits []commit `json:"commits"`
		Timeout bool     `json:"compare_timeout"`
	}
	_, err := c.get(ctx, "/repository/compare", url.Values{"from": {before}, "to": {after}, "straight": {"true"}}, &result)
	if err != nil {
		return nil, err
	}
	if len(result.Commits) < expected || len(result.Commits) > MaxCommits {
		return nil, errors.New("GitLab 未能返回完整推送范围，请在代码关联页按提交号补同步")
	}
	out := []string{}
	for _, entry := range result.Commits {
		if !IsSHA(entry.ID) {
			return nil, fmt.Errorf("GitLab 提交范围包含无效 SHA")
		}
		out = append(out, strings.ToLower(entry.ID))
	}
	return out, nil
}
