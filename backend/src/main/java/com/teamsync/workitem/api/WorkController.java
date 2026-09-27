package com.teamsync.workitem.api;

import com.teamsync.shared.api.ApiResponse;
import com.teamsync.shared.api.PageResult;
import com.teamsync.shared.security.AccountPrincipal;
import com.teamsync.workitem.application.WorkService;
import com.teamsync.workitem.application.WorkAttachmentService;
import com.teamsync.workitem.application.WorkComposeService;
import com.teamsync.workitem.application.WorkDiscussionService;
import com.teamsync.identity.application.IdentityService;
import jakarta.validation.Valid;
import jakarta.validation.constraints.*;
import org.springframework.http.ResponseEntity;
import org.springframework.http.CacheControl;
import org.springframework.http.ContentDisposition;
import org.springframework.http.HttpHeaders;
import org.springframework.http.MediaType;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.web.bind.annotation.*;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.List;
import org.springframework.web.multipart.MultipartFile;
import com.teamsync.shared.api.BusinessException;

@RestController
@RequestMapping("/api/v1/projects/{projectId}/work-items")
public class WorkController {
    private final WorkService work;
    private final WorkDiscussionService discussion;
    private final WorkAttachmentService attachments;
    private final WorkComposeService composer;
    public WorkController(WorkService work, WorkDiscussionService discussion, WorkAttachmentService attachments,
            WorkComposeService composer) {
        this.work = work; this.discussion = discussion; this.attachments = attachments; this.composer = composer;
    }
    @GetMapping
    public ApiResponse<PageResult<WorkService.WorkSummary>> list(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestParam(required = false) String type,
            @RequestParam(required = false) String status, @RequestParam(required = false) String ownerId,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "20") @Min(1) @Max(100) int size) {
        return ApiResponse.of(work.list(user.id(), projectId, type, status, ownerId, page, size));
    }
    @GetMapping("/eligible-members")
    public ApiResponse<List<IdentityService.AccountOption>> eligibleMembers(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestParam(required = false) String subsystemId) {
        return ApiResponse.of(work.eligibleMembers(user.id(), projectId, subsystemId));
    }
    @PostMapping
    public ResponseEntity<ApiResponse<WorkService.WorkDetail>> create(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @RequestBody WorkService.WorkInput input) {
        var result = work.create(user.id(), projectId, input);
        return ResponseEntity.created(URI.create("/api/v1/projects/" + projectId + "/work-items/" + result.item().id()))
                .body(ApiResponse.of(result));
    }
    @PostMapping(value = "/with-attachments", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ResponseEntity<ApiResponse<WorkService.WorkDetail>> createWithAttachments(
            @AuthenticationPrincipal AccountPrincipal user, @PathVariable String projectId,
            @RequestPart("payload") WorkComposeService.Payload payload,
            @RequestPart("files") List<MultipartFile> files) {
        var result = composer.create(user.id(), projectId, payload, files);
        return ResponseEntity.created(URI.create("/api/v1/projects/" + projectId + "/work-items/" + result.item().id()))
                .body(ApiResponse.of(result));
    }
    @GetMapping("/{itemId}")
    public ApiResponse<WorkService.WorkDetail> detail(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId) {
        return ApiResponse.of(work.detail(user.id(), projectId, itemId));
    }
    @PutMapping("/{itemId}")
    public ApiResponse<WorkService.WorkDetail> update(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @RequestBody WorkService.WorkInput input) {
        return ApiResponse.of(work.update(user.id(), projectId, itemId, input));
    }
    @PutMapping(value = "/{itemId}/with-attachments", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ApiResponse<WorkService.WorkDetail> updateWithAttachments(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId,
            @RequestPart("payload") WorkComposeService.Payload payload,
            @RequestPart("files") List<MultipartFile> files) {
        return ApiResponse.of(composer.update(user.id(), projectId, itemId, payload, files));
    }
    @PostMapping("/{itemId}/transition")
    public ApiResponse<WorkService.WorkDetail> transition(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @RequestBody WorkService.TransitionInput input) {
        return ApiResponse.of(work.transition(user.id(), projectId, itemId, input));
    }
    @PutMapping("/{itemId}/blocked")
    public ApiResponse<WorkService.WorkDetail> blocked(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @RequestBody WorkService.BlockInput input) {
        return ApiResponse.of(work.setBlocked(user.id(), projectId, itemId, input));
    }
    @PostMapping("/{itemId}/document-links")
    public ApiResponse<WorkService.WorkDetail> linkDocument(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @Valid @RequestBody DocumentLink input) {
        return ApiResponse.of(work.linkDocument(user.id(), projectId, itemId, input.documentId(), input.versionId()));
    }
    @PostMapping("/{itemId}/dependencies")
    public ApiResponse<WorkService.WorkDetail> addDependency(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @Valid @RequestBody Dependency input) {
        return ApiResponse.of(work.addDependency(user.id(), projectId, itemId, input.predecessorId()));
    }
    @GetMapping("/{itemId}/comments")
    public ApiResponse<PageResult<WorkDiscussionService.CommentView>> comments(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId,
            @RequestParam(defaultValue = "1") @Min(1) @Max(1000000) int page,
            @RequestParam(defaultValue = "50") @Min(1) @Max(100) int size) {
        return ApiResponse.of(discussion.comments(user.id(), projectId, itemId, page, size));
    }
    @PostMapping("/{itemId}/comments")
    public ResponseEntity<ApiResponse<WorkDiscussionService.CommentView>> comment(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @Valid @RequestBody CommentInput input) {
        return ResponseEntity.status(201).body(ApiResponse.of(discussion.comment(user.id(), projectId, itemId,
                input.parentId(), input.body(), input.requestKey(), input.mentionUserIds())));
    }
    @PostMapping(value = "/{itemId}/attachments", consumes = MediaType.MULTIPART_FORM_DATA_VALUE)
    public ResponseEntity<ApiResponse<WorkService.AttachmentView>> upload(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @RequestParam @Min(0) long revision,
            @RequestPart("file") MultipartFile file) {
        return ResponseEntity.status(201).body(ApiResponse.of(attachments.upload(user.id(), projectId, itemId, revision, file)));
    }
    @GetMapping("/{itemId}/attachments/{attachmentId}/download")
    public ResponseEntity<org.springframework.core.io.Resource> download(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @PathVariable String attachmentId) {
        var file = attachments.download(user.id(), projectId, itemId, attachmentId);
        return ResponseEntity.ok().cacheControl(CacheControl.noStore())
                .header("X-Content-Type-Options", "nosniff")
                .header(HttpHeaders.CONTENT_DISPOSITION, ContentDisposition.attachment()
                        .filename(file.fileName(), StandardCharsets.UTF_8).build().toString())
                .contentType(MediaType.parseMediaType(file.mimeType())).contentLength(file.byteSize())
                .body(file.resource());
    }
    @GetMapping("/{itemId}/attachments/{attachmentId}/preview")
    public ResponseEntity<org.springframework.core.io.Resource> preview(@AuthenticationPrincipal AccountPrincipal user,
            @PathVariable String projectId, @PathVariable String itemId, @PathVariable String attachmentId) {
        var file = attachments.download(user.id(), projectId, itemId, attachmentId);
        if (!file.mimeType().startsWith("image/")) throw BusinessException.notFound();
        return ResponseEntity.ok().cacheControl(CacheControl.noStore())
                .header("X-Content-Type-Options", "nosniff")
                .header(HttpHeaders.CONTENT_DISPOSITION, ContentDisposition.inline()
                        .filename(file.fileName(), StandardCharsets.UTF_8).build().toString())
                .contentType(MediaType.parseMediaType(file.mimeType())).contentLength(file.byteSize())
                .body(file.resource());
    }
    public record DocumentLink(@NotBlank String documentId, @NotBlank String versionId) {}
    public record Dependency(@NotBlank String predecessorId) {}
    public record CommentInput(String parentId, @NotBlank String body,
            @NotBlank String requestKey, List<String> mentionUserIds) {}
}
