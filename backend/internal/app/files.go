package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxAttachment = 20 * 1024 * 1024

type Download struct {
	Path, Name, MIME string
	Data             []byte
	Inline           bool
}

func (a *App) sendDownload(w http.ResponseWriter, h *http.Request, d Download) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", d.MIME)
	if d.Name != "" {
		kind := "attachment"
		if d.Inline {
			kind = "inline"
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType(kind, map[string]string{"filename": d.Name}))
	}
	if d.Path != "" {
		f, err := os.Open(d.Path)
		if err != nil {
			a.writeError(w, w.Header().Get("X-Request-ID"), Error{404, "RESOURCE_NOT_FOUND", "资源不存在或无权访问", Object{}})
			return
		}
		defer f.Close()
		stat, err := f.Stat()
		if err != nil {
			return
		}
		http.ServeContent(w, h, d.Name, stat.ModTime(), f)
	} else {
		http.ServeContent(w, h, d.Name, time.Time{}, bytes.NewReader(d.Data))
	}
}
func attachmentView(f Object) Object {
	return selected(f, "id", "file_name", "mime_type", "byte_size", "sha256", "created_at")
}
func (a *App) filePath(key string) string {
	if key == "" || filepath.Base(key) != key || key == "." || key == ".." {
		missing()
	}
	path := filepath.Join(a.Config.FileDir, key)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		missing()
	}
	return path
}
func safeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		name = "attachment"
	}
	chars := []rune(name)
	for length(name) > 200 {
		chars = chars[:len(chars)-1]
		name = string(chars)
	}
	return name
}
func fileMIME(data []byte, name string, evidence bool) string {
	first := make([]byte, 12)
	copy(first, data)
	if bytes.Equal(first[:4], []byte{0x89, 'P', 'N', 'G'}) {
		return "image/png"
	}
	if bytes.Equal(first[:3], []byte{0xff, 0xd8, 0xff}) {
		return "image/jpeg"
	}
	if string(first[:4]) == "RIFF" && string(first[8:12]) == "WEBP" {
		return "image/webp"
	}
	if string(first[:5]) == "%PDF-" {
		return "application/pdf"
	}
	if evidence && string(first[4:8]) == "ftyp" {
		return "video/mp4"
	}
	name = strings.ToLower(name)
	if evidence && (strings.HasSuffix(name, ".txt") || strings.HasSuffix(name, ".log")) && utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
		return "text/plain"
	}
	return ""
}
func (r *Request) storeFile(header *multipart.FileHeader, evidence bool) Object {
	if header == nil || header.Size < 1 || header.Size > maxAttachment {
		invalid("ATTACHMENT_INVALID", "附件大小必须在 1 字节到 20 MiB 之间")
	}
	file, err := header.Open()
	must(err)
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAttachment+1))
	must(err)
	if len(data) < 1 || len(data) > maxAttachment {
		invalid("ATTACHMENT_INVALID", "附件大小必须在 1 字节到 20 MiB 之间")
	}
	kind := fileMIME(data, header.Filename, evidence)
	if kind == "" {
		invalid("ATTACHMENT_INVALID", "附件格式不支持")
	}
	if err := r.App.storageReady(); err != nil {
		abort(500, "FILE_STORAGE_ERROR", "附件暂时无法保存")
	}
	must(os.Chmod(r.App.Config.FileDir, 0700))
	key := id()
	path := filepath.Join(r.App.Config.FileDir, key)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		abort(500, "FILE_STORAGE_ERROR", "附件暂时无法保存")
	}
	r.Rollback = append(r.Rollback, func() { _ = os.Remove(path) })
	_, err = f.Write(data)
	closeErr := f.Close()
	must(err)
	must(closeErr)
	hash := sha256.Sum256(data)
	return Object{"id": id(), "file_name": safeFileName(header.Filename), "mime_type": kind, "byte_size": int64(len(data)), "sha256": hex.EncodeToString(hash[:]), "storage_key": key, "uploaded_by": r.actor(), "created_at": now()}
}
func (r *Request) multipart() {
	if r.HTTP.MultipartForm != nil {
		return
	}
	r.HTTP.Body = http.MaxBytesReader(r.Writer, r.HTTP.Body, maxAttachment+1024*1024)
	if err := r.HTTP.ParseMultipartForm(1024 * 1024); err != nil {
		if strings.Contains(err.Error(), "too large") {
			abort(413, "ATTACHMENT_TOO_LARGE", "单个附件不能超过 20 MiB")
		}
		invalid("INVALID_REQUEST", "附件请求格式不正确")
	}
	r.After = append(r.After, func() { _ = r.HTTP.MultipartForm.RemoveAll() })
	r.Rollback = append(r.Rollback, func() { _ = r.HTTP.MultipartForm.RemoveAll() })
}
func (r *Request) parameterRevision() int64 {
	text := r.HTTP.URL.Query().Get("revision")
	if text == "" && r.HTTP.MultipartForm != nil {
		text = r.HTTP.FormValue("revision")
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 {
		invalid("INVALID_REQUEST", "版本号不正确")
	}
	return n
}
func requestHash(parts ...string) string {
	hash := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(hash[:])
}
func removeFile(path string) { _ = os.Remove(path) }
