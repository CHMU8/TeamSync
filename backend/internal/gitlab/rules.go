// Package gitlab contains the bounded, read-only GitLab adapter and code mapping rules.
package gitlab

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

var fullSHA = regexp.MustCompile(`^(?:[a-fA-F0-9]{40}|[a-fA-F0-9]{64})$`)
var shortSHA = regexp.MustCompile(`^[a-fA-F0-9]{7,64}$`)
var numbers = regexp.MustCompile(`^[1-9][0-9]{0,15}$`)
var workMarker = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_])TS-([1-9][0-9]{0,15})(?:\b|$)`)
var commentMarker = regexp.MustCompile(`(?im)^TeamSync-Comment:[ \t]*([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})[ \t]*$`)

func IsSHA(value string) bool       { return fullSHA.MatchString(value) }
func IsProjectID(value string) bool { return numbers.MatchString(value) }

func BaseURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || strings.ContainsAny(raw, "\r\n\\") {
		return "", errors.New("请填写不含凭据和查询参数的 GitLab 实例地址")
	}
	for _, part := range strings.Split(u.Path, "/") {
		if part == "." || part == ".." {
			return "", errors.New("GitLab 地址路径不正确")
		}
	}
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}

func Allowed(base, configured string) bool {
	for _, raw := range strings.FieldsFunc(configured, func(r rune) bool { return r == ',' || r == '\n' || r == ';' }) {
		value, err := BaseURL(raw)
		if err == nil && value == base {
			return true
		}
	}
	return false
}

func ValidBranch(branch string, pattern bool) bool {
	if branch == "" || len(branch) > 255 || strings.ContainsAny(branch, " \t\r\n\\~^:?[") || strings.Contains(branch, "..") || strings.Contains(branch, "@{") || strings.HasPrefix(branch, "/") || strings.HasSuffix(branch, "/") || strings.Contains(branch, "//") {
		return false
	}
	if strings.HasPrefix(branch, "-") || strings.HasSuffix(branch, ".") || branch == "@" {
		return false
	}
	for _, char := range branch {
		if char < 32 || char == 127 {
			return false
		}
	}
	for _, part := range strings.Split(branch, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	if !pattern && strings.Contains(branch, "*") {
		return false
	}
	if pattern && strings.Contains(branch, "*") && !(strings.HasSuffix(branch, "/*") && strings.Count(branch, "*") == 1) {
		return false
	}
	return true
}

func BranchMatches(pattern, branch string) bool {
	if !ValidBranch(pattern, true) || !ValidBranch(branch, false) {
		return false
	}
	if strings.HasSuffix(pattern, "/*") {
		return strings.HasPrefix(branch, strings.TrimSuffix(pattern, "*"))
	}
	return pattern == branch
}

func Directories(values []string) ([]string, error) {
	if len(values) < 1 || len(values) > 32 {
		return nil, errors.New("请填写 1—32 个系统目录；整个仓库使用 .")
	}
	seen := map[string]bool{}
	for _, raw := range values {
		value := strings.TrimSuffix(strings.TrimSpace(raw), "/")
		if value == "." {
			seen[value] = true
			continue
		}
		if value == "" || len(value) > 512 || strings.HasPrefix(value, "/") || strings.ContainsAny(value, "\\\x00\r\n*?[]:") {
			return nil, errors.New("系统目录须为仓库内的相对目录")
		}
		for _, part := range strings.Split(value, "/") {
			if part == "" || part == "." || part == ".." {
				return nil, errors.New("系统目录不能包含空路径或目录穿越")
			}
		}
		seen[value] = true
	}
	result := []string{}
	for value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result, nil
}

func MatchFiles(directories, files []string) []string {
	seen := map[string]bool{}
	for _, file := range files {
		for _, dir := range directories {
			if dir == "." || file == dir || strings.HasPrefix(file, dir+"/") {
				seen[file] = true
				break
			}
		}
	}
	result := []string{}
	for file := range seen {
		result = append(result, file)
	}
	sort.Strings(result)
	return result
}

func WorkNumbers(text string) []string {
	seen := map[string]bool{}
	for _, match := range workMarker.FindAllStringSubmatch(text, -1) {
		seen[match[1]] = true
	}
	result := []string{}
	for value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
func CommentIDs(text string) []string {
	seen := map[string]bool{}
	for _, match := range commentMarker.FindAllStringSubmatch(text, -1) {
		seen[strings.ToLower(match[1])] = true
	}
	result := []string{}
	for value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func Reference(base, projectPath, kind, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if strings.HasPrefix(value, "http://") || strings.HasPrefix(value, "https://") {
		u, err := url.Parse(value)
		if err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return "", errors.New("请使用不含查询参数或凭据的提交／MR 链接")
		}
		prefix := strings.TrimRight(base, "/") + "/" + projectPath + "/-/"
		part := "commit/"
		if kind == "MR" {
			part = "merge_requests/"
		}
		if !strings.HasPrefix(value, prefix+part) {
			return "", errors.New("链接不属于所选仓库")
		}
		value = strings.TrimPrefix(value, prefix+part)
	}
	if kind == "COMMIT" && shortSHA.MatchString(value) {
		return strings.ToLower(value), nil
	}
	if kind == "MR" && numbers.MatchString(strings.TrimPrefix(value, "!")) {
		return strings.TrimPrefix(value, "!"), nil
	}
	return "", errors.New("请填写真实提交 SHA、MR 编号或所选仓库的对应链接")
}

func TokenKey(raw string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(raw)
	if err != nil || len(key) != 32 {
		return nil, errors.New("GitLab 凭据加密尚未正确配置，请联系管理员")
	}
	return key, nil
}
func Encrypt(rawKey, token, repositoryID string) (string, error) {
	key, err := TokenKey(rawKey)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(token), []byte(repositoryID))
	return base64.StdEncoding.EncodeToString(sealed), nil
}
func Decrypt(rawKey, encoded, repositoryID string) (string, error) {
	key, err := TokenKey(rawKey)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) < gcm.NonceSize() {
		return "", errors.New("GitLab 凭据无法读取，请重新配置")
	}
	plain, err := gcm.Open(nil, data[:gcm.NonceSize()], data[gcm.NonceSize():], []byte(repositoryID))
	if err != nil {
		return "", errors.New("GitLab 凭据无法读取，请核对加密密钥或重新配置")
	}
	return string(plain), nil
}
