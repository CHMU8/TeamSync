package app

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Each draft copy owns a new storage object, so deleting it cannot remove a
// published version's file. Request rollback removes only the new copy.
func (r *Request) copyDocumentAttachment(source Object) Object {
	file, err := os.Open(r.App.filePath(source.String("storage_key")))
	must(err)
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAttachment+1))
	must(err)
	sum := sha256.Sum256(data)
	if int64(len(data)) != source.Int("byte_size") || len(data) > maxAttachment || hex.EncodeToString(sum[:]) != source.String("sha256") {
		conflict("ATTACHMENT_CONTENT_CHANGED", "源附件内容已变化，请先核对已发布附件")
	}
	if err := r.App.storageReady(); err != nil {
		abort(500, "FILE_STORAGE_ERROR", "附件暂时无法保存")
	}
	key := id()
	path := filepath.Join(r.App.Config.FileDir, key)
	copy, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		abort(500, "FILE_STORAGE_ERROR", "附件暂时无法保存")
	}
	r.Rollback = append(r.Rollback, func() { _ = os.Remove(path) })
	_, err = copy.Write(data)
	closeErr := copy.Close()
	must(err)
	must(closeErr)
	return Object{"id": id(), "file_name": source["file_name"], "mime_type": source["mime_type"], "byte_size": source["byte_size"], "sha256": source["sha256"], "storage_key": key, "uploaded_by": r.actor(), "created_at": now()}
}

func draftAttachmentKey(file Object) string {
	return file.String("file_name") + "\x00" + file.String("sha256")
}

func replaceAttachmentReference(text, project, document, oldID, newID string) string {
	base := "/api/v1/projects/" + project + "/documents/" + document + "/attachments/"
	for _, action := range []string{"preview", "download"} {
		text = strings.ReplaceAll(text, base+oldID+"/"+action, base+newID+"/"+action)
	}
	return text
}

func (r *Request) reuseDocumentAttachments() Object {
	document := r.document(true)
	body := r.body()
	rev := body.Integer("revision", 0, 1<<62)
	revision(document, rev, "STALE_DOCUMENT", "草稿已变化，请刷新后再沿用附件")
	doc := document.String("id")
	version := r.one("SELECT id FROM ts_document_version WHERE document_id=? AND id=?", doc, body.Text("versionId"))
	if version == nil {
		missing()
	}
	current := map[string]Object{}
	for _, file := range r.query("SELECT * FROM ts_document_attachment WHERE document_id=? AND version_id IS NULL ORDER BY created_at,id", doc) {
		current[draftAttachmentKey(file)] = file
	}
	text, summary := document.String("draft_body"), document.String("summary")
	added := false
	for _, source := range r.query("SELECT * FROM ts_document_attachment WHERE document_id=? AND version_id=? ORDER BY created_at,id", doc, version["id"]) {
		key := draftAttachmentKey(source)
		file := current[key]
		if file == nil {
			file = r.copyDocumentAttachment(source)
			r.exec("INSERT INTO ts_document_attachment(id,document_id,file_name,mime_type,byte_size,sha256,storage_key,uploaded_by,created_at) VALUES(?,?,?,?,?,?,?,?,?)", file["id"], doc, file["file_name"], file["mime_type"], file["byte_size"], file["sha256"], file["storage_key"], r.actor(), file["created_at"])
			current[key] = file
			added = true
		} else {
			// A matching draft record is usable only while its physical file exists.
			r.App.filePath(file.String("storage_key"))
		}
		text = replaceAttachmentReference(text, document.String("project_id"), doc, source.String("id"), file.String("id"))
		summary = replaceAttachmentReference(summary, document.String("project_id"), doc, source.String("id"), file.String("id"))
	}
	if added || text != document.String("draft_body") || summary != document.String("summary") {
		r.exec("UPDATE ts_document SET draft_body=?,summary=?,revision=revision+1,draft_dirty=TRUE,updated_at=? WHERE id=? AND revision=?", text, summary, now(), doc, rev)
		r.audit(document.String("project_id"), "DOCUMENT_ATTACHMENTS_REUSED", version.String("id"))
	}
	return r.documentDetail(r.document(false))
}
