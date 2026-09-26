package com.teamsync.document.application;

import com.teamsync.document.persistence.DocumentRepository;
import com.teamsync.document.persistence.DocumentRepository.AttachmentRow;
import com.teamsync.document.persistence.DocumentRepository.DocumentRow;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.shared.api.BusinessException;
import org.springframework.core.io.FileSystemResource;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.web.multipart.MultipartFile;
import java.time.Instant;
import java.util.UUID;

@Service
public class DocumentAttachmentService {
    private final DocumentRepository documents;
    private final DocumentService documentService;
    private final AttachmentStore store;
    private final IdentityService identities;
    public DocumentAttachmentService(DocumentRepository documents, DocumentService documentService,
            AttachmentStore store, IdentityService identities) {
        this.documents = documents; this.documentService = documentService; this.store = store; this.identities = identities;
    }
    @Transactional
    public DocumentService.AttachmentView upload(String actorId, String projectId, String documentId,
            long revision, MultipartFile file) {
        identities.serializePermissionChange();
        DocumentRow row = documentService.requireEditableRow(actorId, projectId, documentId, true);
        if (row.revision() != revision) throw stale();
        AttachmentStore.Stored stored = store.save(file);
        onRollback(() -> store.delete(stored.storageKey()));
        AttachmentRow attachment = new AttachmentRow(UUID.randomUUID().toString(), documentId, null,
                stored.fileName(), stored.mimeType(), stored.byteSize(), stored.sha256(), stored.storageKey(),
                actorId, Instant.now());
        documents.insertAttachment(attachment);
        if (documents.touchDraft(documentId, revision, Instant.now()) != 1) throw stale();
        documentService.audit(projectId, actorId, "DOCUMENT_ATTACHMENT_ADDED", attachment.id());
        return DocumentService.AttachmentView.from(attachment);
    }
    @Transactional
    public void removeDraft(String actorId, String projectId, String documentId, String attachmentId, long revision) {
        identities.serializePermissionChange();
        DocumentRow row = documentService.requireEditableRow(actorId, projectId, documentId, true);
        if (row.revision() != revision) throw stale();
        AttachmentRow attachment = documents.attachment(documentId, attachmentId);
        if (attachment == null || attachment.versionId() != null) throw BusinessException.notFound();
        if (documents.deleteDraftAttachment(documentId, attachmentId) != 1) throw BusinessException.notFound();
        if (documents.touchDraft(documentId, revision, Instant.now()) != 1) throw stale();
        documentService.audit(projectId, actorId, "DOCUMENT_ATTACHMENT_REMOVED", attachmentId);
        onCommit(() -> store.delete(attachment.storageKey()));
    }
    @Transactional(readOnly = true)
    public Download download(String actorId, String projectId, String documentId, String attachmentId) {
        DocumentRow row = documentService.requireReadableRow(actorId, projectId, documentId);
        AttachmentRow attachment = documents.attachment(documentId, attachmentId);
        if (attachment == null) throw BusinessException.notFound();
        if (attachment.versionId() == null && !documentService.canEdit(actorId, row)) throw BusinessException.notFound();
        return new Download(attachment.fileName(), attachment.mimeType(), attachment.byteSize(),
                store.resource(attachment.storageKey()));
    }
    private static BusinessException stale() {
        return new BusinessException(HttpStatus.CONFLICT, "STALE_DOCUMENT", "草稿已变化，请刷新后重试");
    }
    private static void onRollback(Runnable action) {
        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override public void afterCompletion(int status) {
                if (status != STATUS_COMMITTED) try { action.run(); } catch (Exception ignored) { }
            }
        });
    }
    private static void onCommit(Runnable action) {
        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override public void afterCommit() { action.run(); }
        });
    }
    public record Download(String fileName, String mimeType, long byteSize, FileSystemResource resource) {}
}
