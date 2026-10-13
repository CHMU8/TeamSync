// Package clientcli is the user-facing HTTP client. It needs no database access.
package clientcli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type Client struct {
	Base, Token string
	HTTP        *http.Client
}

func New(base, token string) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("TEAMSYNC_URL 应为合拍站点根地址，不含凭据、路径或查询参数")
	}
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return nil, fmt.Errorf("请在本机环境变量 TEAMSYNC_AI_TOKEN 配置个人令牌")
	}
	return &Client{Base: strings.TrimRight(base, "/"), Token: token, HTTP: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (c *Client) Request(method, path string, body any, key string) (map[string]any, error) {
	var data []byte
	var err error
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	for attempt := 0; attempt < 3; attempt++ {
		r, err := http.NewRequest(method, c.Base+"/api/v1"+path, bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("请求地址不正确")
		}
		r.Header.Set("Authorization", "Bearer "+c.Token)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Teamsync-Client", "teamsync-cli")
		if key != "" {
			r.Header.Set("Idempotency-Key", key)
		}
		resp, err := c.HTTP.Do(r)
		if err != nil {
			return nil, fmt.Errorf("无法连接合拍；写入结果未知时请使用相同 requestKey 核对或重试")
		}
		encoded, err := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
		resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("无法读取响应")
		}
		if resp.StatusCode == 429 && attempt < 2 {
			delay, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			if delay < 1 || delay > 30 {
				return nil, fmt.Errorf("调用过于频繁，请按服务端 Retry-After 稍后重试")
			}
			time.Sleep(time.Duration(delay) * time.Second)
			continue
		}
		var envelope struct {
			Data    map[string]any `json:"data"`
			Message string         `json:"message"`
			Code    string         `json:"code"`
		}
		if json.Unmarshal(encoded, &envelope) != nil {
			return nil, fmt.Errorf("服务端返回无法识别的响应（HTTP %d）", resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("%s（%s，HTTP %d）", envelope.Message, envelope.Code, resp.StatusCode)
		}
		if envelope.Data == nil {
			return nil, fmt.Errorf("服务端响应缺少 data")
		}
		return envelope.Data, nil
	}
	return nil, fmt.Errorf("调用过于频繁")
}

func fromEnvironment() (*Client, error) {
	return New(os.Getenv("TEAMSYNC_URL"), os.Getenv("TEAMSYNC_AI_TOKEN"))
}
