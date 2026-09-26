package com.teamsync.document.api;

import com.teamsync.document.application.DocumentAttachmentService;
import com.teamsync.document.application.DocumentDiscussionService;
import com.teamsync.document.application.DocumentService;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.api.PageResult;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.shared.security.AccountPrincipal;
import jakarta.validation.Valid;
import jakarta.validation.constraints.*;
import org.springframework.http.CacheControl;
import org.springframework.http.ContentDisposition;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.multipart.MultipartFile;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.List;

@RestController
@RequestMapping("/api/v1/projects/{projectId}/documents")
public class DocumentController {
    private final DocumentService documents;
    private final DocumentDiscussionService discussion;
    private final DocumentAttachmentService attachments;
    public DocumentController(DocumentService documents, DocumentDiscussionService discussion,
            DocumentAttachmentService attachments) {
        this.documents = documents; this.discussion = discussion; this.attachments = attachments;
    }
    @GetMapping
    public ApiResponse<PageResult<DocumentService.DocumentSummary>> list(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(documents.list(user.id(), projectId, page, size));
    }
    @PostMapping
    public ResponseEntity<ApiResponse<DocumentService.DocumentDetail>> create(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @Valid @RequestBody CreateDocument request) {
        var created = documents.create(user.id(), projectId, request.subsystemId(), request.type(), request.title(),
                request.summary(), request.body(), request.linkUrl(), request.linkKind(), request.openApiSource());
        return ResponseEntity.created(URI.create("/api/v1/projects/" + projectId + "/documents/" + created.document().id()))
                .body(ApiResponse.of(created));
    }
    @GetMapping("/{documentId}")
    public ResponseEntity<ApiResponse<DocumentService.DocumentDetail>> detail(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId) {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore())
                .body(ApiResponse.of(documents.detail(user.id(), projectId, documentId)));
    }
    @PutMapping("/{documentId}/draft")
    public ApiResponse<DocumentService.DocumentDetail> saveDraft(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @Valid @RequestBody DraftChange request) {
        return ApiResponse.of(documents.saveDraft(user.id(), projectId, documentId, request.revision(), request.title(),
                request.summary(), request.body(), request.linkUrl(), request.linkKind(), request.openApiSource()));
    }
    @PostMapping("/{documentId}/publish")
    public ApiResponse<DocumentService.VersionView> publish(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @Valid @RequestBody PublishChange request) {
        return ApiResponse.of(documents.publish(user.id(), projectId, documentId, request.revision(),
                request.versionLabel(), request.changeSummary(), request.notifyUserIds(), request.confirmUserIds()));
    }
    @GetMapping("/{documentId}/versions")
    public ApiResponse<List<DocumentService.VersionView>> versions(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId) {
        return ApiResponse.of(documents.versions(user.id(), projectId, documentId));
    }
    @GetMapping("/{documentId}/versions/{versionId}")
    public ResponseEntity<ApiResponse<DocumentService.VersionView>> version(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @PathVariable String versionId) {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore())
                .body(ApiResponse.of(documents.version(user.id(), projectId, documentId, versionId)));
    }
    @GetMapping(value = "/{documentId}/versions/{versionId}/content", produces = "text/markdown;charset=UTF-8")
    public ResponseEntity<String> markdown(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String projectId,
            @PathVariable String documentId, @PathVariable String versionId) {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore())
                .contentType(MediaType.parseMediaType("text/markdown;charset=UTF-8"))
                .body(documents.version(user.id(), projectId, documentId, versionId).body());
    }
    @GetMapping(value = "/{documentId}/versions/{versionId}/openapi", produces = MediaType.APPLICATION_JSON_VALUE)
    public ResponseEntity<String> openApi(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String projectId,
            @PathVariable String documentId, @PathVariable String versionId) {
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).contentType(MediaType.APPLICATION_JSON)
                .header(HttpHeaders.CONTENT_DISPOSITION, ContentDisposition.attachment()
                        .filename("openapi-" + versionId + ".json", StandardCharsets.UTF_8).build().toString())
                .body(documents.exportOpenApi(user.id(), projectId, documentId, versionId));
    }
    @GetMapping("/{documentId}/mention-candidates")
    public ApiResponse<List<IdentityService.AccountOption>> candidates(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId) {
        return ApiResponse.of(discussion.mentionCandidates(user.id(), projectId, documentId));
    }
    @GetMapping("/{documentId}/comments")
    public ApiResponse<PageResult<DocumentDiscussionService.CommentView>> comments(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @RequestParam(required = false) String versionId,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "50") @Min(1) @Max(100) int size) {
        return ApiResponse.of(discussion.comments(user.id(), projectId, documentId, versionId, page, size));
    }
    @PostMapping("/{documentId}/comments")
    public ResponseEntity<ApiResponse<DocumentDiscussionService.CommentView>> comment(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @Valid @RequestBody CommentChange request) {
        return ResponseEntity.status(201).body(ApiResponse.of(discussion.comment(user.id(), projectId, documentId,
                request.versionId(), request.parentId(), request.anchorLine(), request.body(), request.requestKey(),
                request.mentionUserIds())));
    }
    @PostMapping("/{documentId}/comments/{commentId}/resolve")
    public ApiResponse<DocumentDiscussionService.CommentView> resolve(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @PathVariable String commentId,
            @Valid @RequestBody ResolveChange request) {
        return ApiResponse.of(discussion.resolve(user.id(), projectId, documentId, commentId, request.resolved()));
    }
    @PostMapping("/{documentId}/follow")
    public ResponseEntity<Void> follow(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String projectId,
            @PathVariable String documentId) {
        discussion.follow(user.id(), projectId, documentId, true);
        return ResponseEntity.noContent().build();
    }
    @DeleteMapping("/{documentId}/follow")
    public ResponseEntity<Void> unfollow(@AuthenticationPrincipal AccountPrincipal user, @PathVariable String projectId,
            @PathVariable String documentId) {
        discussion.follow(user.id(), projectId, documentId, false);
        return ResponseEntity.noContent().build();
    }
    @PostMapping(value = "/{documentId}/attachments", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ResponseEntity<ApiResponse<DocumentService.AttachmentView>> upload(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @RequestParam @Min(0) long revision,
            @RequestPart("file") MultipartFile file) {
        var attachment = attachments.upload(user.id(), projectId, documentId, revision, file);
        return ResponseEntity.status(201).body(ApiResponse.of(attachment));
    }
    @DeleteMapping("/{documentId}/attachments/{attachmentId}")
    public ResponseEntity<Void> removeAttachment(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @PathVariable String attachmentId,
            @RequestParam @Min(0) long revision) {
        attachments.removeDraft(user.id(), projectId, documentId, attachmentId, revision);
        return ResponseEntity.noContent().build();
    }
    @GetMapping("/{documentId}/attachments/{attachmentId}/download")
    public ResponseEntity<org.springframework.core.io.Resource> download(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @PathVariable String attachmentId) {
        var file = attachments.download(user.id(), projectId, documentId, attachmentId);
        return ResponseEntity.ok().cacheControl(CacheControl.noStore())
                .header("X-Content-Type-Options", "nosniff")
                .header(HttpHeaders.CONTENT_DISPOSITION, ContentDisposition.attachment()
                        .filename(file.fileName(), StandardCharsets.UTF_8).build().toString())
                .contentType(MediaType.parseMediaType(file.mimeType())).contentLength(file.byteSize())
                .body(file.resource());
    }
    @GetMapping("/{documentId}/attachments/{attachmentId}/preview")
    public ResponseEntity<org.springframework.core.io.Resource> preview(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String documentId, @PathVariable String attachmentId) {
        var file = attachments.download(user.id(), projectId, documentId, attachmentId);
        if (!file.mimeType().startsWith("image/")) throw BusinessException.notFound();
        return ResponseEntity.ok().cacheControl(CacheControl.noStore())
                .header("X-Content-Type-Options", "nosniff")
                .header(HttpHeaders.CONTENT_DISPOSITION, ContentDisposition.inline()
                        .filename(file.fileName(), StandardCharsets.UTF_8).build().toString())
                .contentType(MediaType.parseMediaType(file.mimeType())).contentLength(file.byteSize())
                .body(file.resource());
    }
    public record CreateDocument(String subsystemId, @NotBlank String type, @NotBlank String title,
            String summary, String body, String linkUrl, String linkKind, String openApiSource) {}
    public record DraftChange(@Min(0) long revision, @NotBlank String title, String summary, String body,
            String linkUrl, String linkKind, String openApiSource) {}
    public record PublishChange(@Min(0) long revision, @NotBlank String versionLabel,
            @NotBlank String changeSummary, List<String> notifyUserIds, List<String> confirmUserIds) {}
    public record CommentChange(String versionId, String parentId, Integer anchorLine, @NotBlank String body,
            @NotBlank String requestKey, List<String> mentionUserIds) {}
    public record ResolveChange(@NotNull Boolean resolved) {}
}
