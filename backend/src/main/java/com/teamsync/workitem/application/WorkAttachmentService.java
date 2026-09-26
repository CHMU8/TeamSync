package com.teamsync.workitem.application;

import com.teamsync.document.application.AttachmentStore;
import com.teamsync.identity.application.IdentityService;
import com.teamsync.shared.api.BusinessException;
import com.teamsync.workitem.persistence.WorkRepository;
import com.teamsync.workitem.persistence.WorkRepository.AttachmentRow;
import org.springframework.core.io.FileSystemResource;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Service;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionSynchronization;
import org.springframework.transaction.support.TransactionSynchronizationManager;
import org.springframework.web.multipart.MultipartFile;
import java.time.Instant;
import java.util.Set;
import java.util.UUID;

@Service
public class WorkAttachmentService {
    private final WorkRepository work;
    private final WorkService service;
    private final AttachmentStore store;
    private final IdentityService identities;
    public WorkAttachmentService(WorkRepository work, WorkService service, AttachmentStore store,
            IdentityService identities) {
        this.work = work; this.service = service; this.store = store; this.identities = identities;
    }
    @Transactional
    public WorkService.AttachmentView upload(String actorId, String projectId, String itemId,
            long revision, MultipartFile file) {
        identities.serializePermissionChange();
        var row = service.requireWritable(actorId, projectId, itemId);
        if (row.revision() != revision) throw stale();
        if (Set.of("DONE", "CLOSED", "CANCELLED", "WONT_FIX").contains(row.status()))
            throw new BusinessException(HttpStatus.CONFLICT, "WORK_CLOSED", "已结束的工作项不能添加复现材料");
        AttachmentStore.Stored stored = store.saveEvidence(file);
        TransactionSynchronizationManager.registerSynchronization(new TransactionSynchronization() {
            @Override public void afterCompletion(int status) {
                if (status != STATUS_COMMITTED) try { store.delete(stored.storageKey()); } catch (Exception ignored) { }
            }
        });
        AttachmentRow attachment = new AttachmentRow(UUID.randomUUID().toString(), projectId, itemId,
                stored.fileName(), stored.mimeType(), stored.byteSize(), stored.sha256(), stored.storageKey(),
                actorId, Instant.now());
        work.insertAttachment(attachment);
        if (work.touch(itemId, revision, Instant.now()) != 1) throw stale();
        work.event(new WorkRepository.EventRow(UUID.randomUUID().toString(), itemId, actorId, "",
                "ATTACHMENT_ADDED", row.status(), row.status(), stored.fileName(), Instant.now()));
        return WorkService.AttachmentView.from(attachment);
    }
    @Transactional(readOnly = true)
    public Download download(String actorId, String projectId, String itemId, String attachmentId) {
        service.requireReadable(actorId, projectId, itemId);
        AttachmentRow attachment = work.attachment(itemId, attachmentId);
        if (attachment == null) throw BusinessException.notFound();
        return new Download(attachment.fileName(), attachment.mimeType(), attachment.byteSize(),
                store.resource(attachment.storageKey()));
    }
    private static BusinessException stale() {
        return new BusinessException(HttpStatus.CONFLICT, "STALE_WORK_ITEM", "工作项已变化，请刷新后重试");
    }
    public record Download(String fileName, String mimeType, long byteSize, FileSystemResource resource) {}
}
