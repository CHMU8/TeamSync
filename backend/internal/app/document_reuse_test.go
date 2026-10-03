package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/CHMU8/TeamSync/backend/internal/config"
)

func TestAttachmentReferencesStayWithinDocument(t *testing.T) {
	old := "/api/v1/projects/p/documents/d/attachments/old/preview"
	other := "/api/v1/projects/p/documents/other/attachments/old/preview"
	text := replaceAttachmentReference("![one]("+old+") ![other]("+other+")", "p", "d", "old", "new")
	if text != "![one](/api/v1/projects/p/documents/d/attachments/new/preview) ![other]("+other+")" {
		t.Fatal("copy changed an unrelated document reference")
	}
}

func testDocumentAttachmentReuse(t *testing.T, c config.Config, store *Store, admin *apiClient, clients map[string]*apiClient, users map[string]string) {
	ctx := context.Background()
	p := object(admin.call("POST", "/api/v1/projects", Object{"name": "已发布附件沿用验证"}).expect(t, 201).O()["project"])
	base := "/api/v1/projects/" + p.String("id")
	for role, user := range users {
		admin.call("POST", base+"/members", Object{"userId": user, "roles": []string{role}}).expect(t, 201)
	}
	defer func() {
		preview := admin.call("GET", base+"/deletion-preview", nil).expect(t, 200).O()
		admin.call("DELETE", base, Object{"confirmName": p["name"], "confirmationToken": preview["confirmationToken"]}).expect(t, 204)
	}()
	makeVersion := func(t *testing.T) (string, Object, Object, Object, int64) {
		doc := object(admin.call("POST", base+"/documents", Object{"type": "MARKDOWN", "title": "资料沿用", "body": "正文"}).expect(t, 201).O()["document"])
		path := base + "/documents/" + doc.String("id")
		png := admin.upload("POST", path+"/attachments?revision=0", nil, "file", "diagram.png", []byte("\x89PNG\r\n\x1a\nfixture-original")).expect(t, 201).O()
		pdf := admin.upload("POST", path+"/attachments?revision=1", nil, "file", "notes.pdf", []byte("%PDF-1.7 fixture")).expect(t, 201).O()
		image := path + "/attachments/" + png.String("id") + "/preview"
		admin.call("PUT", path+"/draft", Object{"revision": 2, "title": "资料沿用", "summary": "![摘要](" + image + ")", "body": "![正文](" + image + ")"}).expect(t, 200)
		version := admin.call("POST", path+"/publish", Object{"revision": 3, "versionLabel": "v1", "changeSummary": "初次发布"}).expect(t, 200).O()
		return path, version, png, pdf, 4
	}
	t.Run("reuse_copies_files_without_changing_published_version_and_is_deduplicated", func(t *testing.T) {
		path, version, original, _, rev := makeVersion(t)
		clients["DEVELOPMENT"].call("POST", path+"/attachments/reuse", Object{"revision": rev, "versionId": version["id"]}).expect(t, 403)
		admin.call("POST", path+"/attachments/reuse", Object{"revision": rev, "versionId": id()}).expect(t, 404)
		reused := admin.call("POST", path+"/attachments/reuse", Object{"revision": rev, "versionId": version["id"]}).expect(t, 200).O()
		draft := object(reused["draft"])
		files := objects(draft["attachments"])
		if len(files) != 2 || draft.Int("revision") != 5 {
			t.Fatal("published files did not become a separate draft set")
		}
		var copied Object
		for _, file := range files {
			if file.String("fileName") == "diagram.png" {
				copied = file
			}
		}
		if copied.String("id") == original.String("id") || copied.String("sha256") != original.String("sha256") {
			t.Fatal("draft shared a published attachment identity or changed its contents")
		}
		if draft.String("body") != "![正文]("+path+"/attachments/"+copied.String("id")+"/preview)" || draft.String("summary") != "![摘要]("+path+"/attachments/"+copied.String("id")+"/preview)" {
			t.Fatal("copied inline image references were not updated")
		}
		unchanged := admin.call("GET", path+"/versions/"+version.String("id"), nil).expect(t, 200).O()
		if unchanged.String("body") != version.String("body") || objects(unchanged["attachments"])[0].String("id") != objects(version["attachments"])[0].String("id") {
			t.Fatal("reuse modified the immutable published version")
		}
		admin.call("POST", path+"/attachments/reuse", Object{"revision": rev, "versionId": version["id"]}).expect(t, 409)
		retry := object(admin.call("POST", path+"/attachments/reuse", Object{"revision": 5, "versionId": version["id"]}).expect(t, 200).O()["draft"])
		if len(objects(retry["attachments"])) != 2 || retry.Int("revision") != 5 {
			t.Fatal("reuse duplicated attachments or changed the revision without changes")
		}
		admin.upload("POST", path+"/attachments?revision=5", nil, "file", "diagram.png", []byte("\x89PNG\r\n\x1a\nfixture-different")).expect(t, 201)
		retry = object(admin.call("POST", path+"/attachments/reuse", Object{"revision": 6, "versionId": version["id"]}).expect(t, 200).O()["draft"])
		if len(objects(retry["attachments"])) != 3 {
			t.Fatal("same-name attachments with different content were discarded")
		}
		admin.call("POST", path+"/publish", Object{"revision": 6, "versionLabel": "v2", "changeSummary": "沿用附件"}).expect(t, 200)
		admin.call("GET", path+"/attachments/"+original.String("id")+"/download", nil).expect(t, 200)
		admin.call("GET", path+"/attachments/"+copied.String("id")+"/download", nil).expect(t, 200)
	})
	t.Run("missing_source_file_rolls_back_database_and_new_files", func(t *testing.T) {
		path, version, _, missingFile, rev := makeVersion(t)
		key := store.One(ctx, store.DB, "SELECT storage_key FROM ts_document_attachment WHERE id=?", missingFile["id"]).String("storage_key")
		if err := os.Remove(filepath.Join(c.FileDir, key)); err != nil {
			t.Fatal(err)
		}
		before, err := os.ReadDir(c.FileDir)
		if err != nil {
			t.Fatal(err)
		}
		admin.call("POST", path+"/attachments/reuse", Object{"revision": rev, "versionId": version["id"]}).expect(t, 404)
		detail := admin.call("GET", path, nil).expect(t, 200).O()
		draft := object(detail["draft"])
		after, err := os.ReadDir(c.FileDir)
		if err != nil {
			t.Fatal(err)
		}
		if len(objects(draft["attachments"])) != 0 || draft.Int("revision") != rev || len(before) != len(after) {
			t.Fatal("failed reuse left partial draft data or copied files")
		}
	})
	t.Run("archive_blocks_attachment_reuse", func(t *testing.T) {
		path, version, _, _, rev := makeVersion(t)
		project := object(admin.call("GET", base, nil).expect(t, 200).O()["project"])
		admin.call("POST", base+"/archive", Object{"revision": project["revision"]}).expect(t, 200)
		admin.call("POST", path+"/attachments/reuse", Object{"revision": rev, "versionId": version["id"]}).expect(t, 409)
		project = object(admin.call("GET", base, nil).expect(t, 200).O()["project"])
		admin.call("POST", base+"/restore", Object{"revision": project["revision"]}).expect(t, 200)
	})
}
