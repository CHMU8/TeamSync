package gitlab

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Remote struct {
	URL, Base, Path string
}

var scpRemote = regexp.MustCompile(`^([A-Za-z0-9_-]+)@([A-Za-z0-9.-]+):([^\s]+)$`)

// ParseRemote accepts clone addresses, not URLs containing authentication secrets.
// An optional API base handles GitLab installed below a URL prefix or a separate SSH port.
func ParseRemote(raw, apiBase string) (Remote, error) {
	value := strings.TrimSpace(raw)
	if len(value) > 1024 || strings.ContainsAny(value, "\r\n\x00\\") {
		return Remote{}, errors.New("请填写有效的 HTTPS 或 SSH Git 远程仓库地址")
	}
	if match := scpRemote.FindStringSubmatch(value); match != nil {
		value = "ssh://" + match[1] + "@" + match[2] + "/" + match[3]
	}
	u, err := url.Parse(value)
	if err != nil || !containsScheme(u.Scheme) || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return Remote{}, errors.New("请填写 HTTPS 或 SSH Git 远程仓库地址，不要填写本机路径")
	}
	if u.User != nil {
		if _, password := u.User.Password(); password || u.Scheme != "ssh" || u.User.Username() == "" {
			return Remote{}, errors.New("仓库地址不能包含密码或令牌，请使用单独的访问令牌输入框")
		}
	}
	if u.RawPath != "" || strings.ContainsAny(u.Path, "?#\\\r\n\x00") {
		return Remote{}, errors.New("仓库路径不正确")
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimSuffix(strings.TrimRight(u.Path, "/"), ".git")
	fullPath := strings.TrimPrefix(u.Path, "/")
	if !validProjectPath(fullPath) || !strings.Contains(fullPath, "/") || strings.ContainsAny(fullPath, " \t:") {
		return Remote{}, errors.New("仓库地址需要包含命名空间和仓库名，例如 group/repository.git")
	}
	base := u.Scheme + "://" + u.Host
	if u.Scheme == "ssh" {
		host := u.Hostname()
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		base = "https://" + host
	}
	if strings.TrimSpace(apiBase) != "" {
		base, err = BaseURL(apiBase)
		if err != nil {
			return Remote{}, err
		}
		b, _ := url.Parse(base)
		if !strings.EqualFold(b.Hostname(), u.Hostname()) {
			return Remote{}, errors.New("GitLab 实例地址与仓库地址必须使用同一主机")
		}
		if b.Path != "" && u.Scheme != "ssh" {
			if !strings.HasPrefix(u.Path, b.Path+"/") {
				return Remote{}, errors.New("仓库地址不在所填写的 GitLab 实例路径中")
			}
			fullPath = strings.TrimPrefix(u.Path, b.Path+"/")
		}
	}
	if !validProjectPath(fullPath) || !strings.Contains(fullPath, "/") {
		return Remote{}, errors.New("仓库路径需要包含命名空间和仓库名")
	}
	u.Path += ".git"
	return Remote{URL: u.String(), Base: base, Path: fullPath}, nil
}

func containsScheme(scheme string) bool {
	return scheme == "https" || scheme == "http" || scheme == "ssh"
}

func safeDestination(ip net.IP) bool {
	return ip != nil && ip.IsGlobalUnicast() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() && !ip.Equal(net.ParseIP("100.100.100.200")) && !ip.Equal(net.ParseIP("fd00:ec2::254"))
}

// Private enterprise GitLab addresses are supported. Loopback, link-local and
// metadata addresses are denied; the address actually dialed is the one checked.
func guardedDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errors.New("GitLab 连接地址不正确")
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("无法解析 GitLab 主机")
	}
	for _, candidate := range ips {
		if !safeDestination(candidate.IP) {
			return nil, errors.New("GitLab 地址不能指向本机或链路本地服务")
		}
	}
	dialer := net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	for _, candidate := range ips {
		connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(candidate.IP.String(), port))
		if err == nil {
			return connection, nil
		}
	}
	return nil, errors.New("无法连接 GitLab 主机")
}

var selfServiceTransport = func() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = guardedDial
	return transport
}()
