package com.teamsync.document.application;

import com.teamsync.shared.api.BusinessException;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.core.io.FileSystemResource;
import org.springframework.http.HttpStatus;
import org.springframework.stereotype.Component;
import org.springframework.web.multipart.MultipartFile;
import java.io.IOException;
import java.io.InputStream;
import java.nio.ByteBuffer;
import java.nio.charset.CodingErrorAction;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.nio.file.attribute.PosixFilePermissions;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.HexFormat;
import java.util.UUID;

@Component
public class AttachmentStore {
    private static final long MAX_BYTES = 20L * 1024 * 1024;
    private final Path root;
    public AttachmentStore(@Value("${teamsync.files.directory}") String directory) {
        this.root = Path.of(directory).toAbsolutePath().normalize();
    }
    public Stored save(MultipartFile file) {
        return save(file, false);
    }
    public Stored saveEvidence(MultipartFile file) {
        return save(file, true);
    }
    private Stored save(MultipartFile file, boolean evidence) {
        if (file == null || file.isEmpty() || file.getSize() > MAX_BYTES)
            throw invalid("附件大小必须在 1 字节到 20 MiB 之间");
        Path temporary = null;
        try {
            Files.createDirectories(root);
            if (!Files.isDirectory(root) || Files.isSymbolicLink(root)) throw new IOException("Invalid storage directory");
            try { Files.setPosixFilePermissions(root, PosixFilePermissions.fromString("rwx------")); }
            catch (UnsupportedOperationException ignored) { /* Windows uses its own ACL model. */ }
            temporary = Files.createTempFile(root, "upload-", ".tmp");
            try (InputStream input = file.getInputStream()) { Files.copy(input, temporary, StandardCopyOption.REPLACE_EXISTING); }
            long size = Files.size(temporary);
            if (size == 0 || size > MAX_BYTES) throw invalid("附件大小必须在 1 字节到 20 MiB 之间");
            String mime = detectMime(temporary, file.getOriginalFilename(), evidence);
            if (mime == null) throw invalid(evidence
                    ? "仅支持 PNG、JPEG、WebP、PDF、MP4 和 UTF-8 文本日志"
                    : "仅支持 PNG、JPEG、WebP 图片和 PDF 附件");
            String checksum = sha256(temporary);
            String key = UUID.randomUUID().toString();
            try { Files.move(temporary, root.resolve(key), StandardCopyOption.ATOMIC_MOVE); }
            catch (java.nio.file.AtomicMoveNotSupportedException ex) { Files.move(temporary, root.resolve(key)); }
            temporary = null;
            return new Stored(safeName(file.getOriginalFilename()), mime, size, checksum, key);
        } catch (BusinessException ex) {
            throw ex;
        } catch (IOException ex) {
            throw new BusinessException(HttpStatus.INTERNAL_SERVER_ERROR, "FILE_STORAGE_ERROR", "附件暂时无法保存");
        } finally {
            if (temporary != null) try { Files.deleteIfExists(temporary); } catch (IOException ignored) { }
        }
    }
    public FileSystemResource resource(String key) {
        Path path = root.resolve(key).normalize();
        if (!path.getParent().equals(root) || !Files.isRegularFile(path) || Files.isSymbolicLink(path))
            throw BusinessException.notFound();
        return new FileSystemResource(path);
    }
    public void delete(String key) {
        try { Files.deleteIfExists(root.resolve(key)); }
        catch (IOException ex) { throw new BusinessException(HttpStatus.INTERNAL_SERVER_ERROR, "FILE_STORAGE_ERROR", "附件暂时无法删除"); }
    }
    private static String safeName(String original) {
        String name = original == null ? "attachment" : original.replaceAll("[\\p{Cntrl}/\\\\]", "_").trim();
        if (name.isEmpty()) name = "attachment";
        return name.length() > 200 ? name.substring(0, 200) : name;
    }
    private static String detectMime(Path file, String originalName, boolean evidence) throws IOException {
        byte[] first = new byte[12];
        try (InputStream input = Files.newInputStream(file)) { input.readNBytes(first, 0, first.length); }
        if (first[0] == (byte) 0x89 && first[1] == 'P' && first[2] == 'N' && first[3] == 'G') return "image/png";
        if (first[0] == (byte) 0xff && first[1] == (byte) 0xd8 && first[2] == (byte) 0xff) return "image/jpeg";
        if (first[0] == 'R' && first[1] == 'I' && first[2] == 'F' && first[3] == 'F'
                && first[8] == 'W' && first[9] == 'E' && first[10] == 'B' && first[11] == 'P') return "image/webp";
        if (first[0] == '%' && first[1] == 'P' && first[2] == 'D' && first[3] == 'F' && first[4] == '-') return "application/pdf";
        if (evidence && first[4] == 'f' && first[5] == 't' && first[6] == 'y' && first[7] == 'p') return "video/mp4";
        if (evidence && originalName != null && originalName.toLowerCase(java.util.Locale.ROOT).matches(".*\\.(txt|log)")) {
            byte[] bytes = Files.readAllBytes(file);
            for (byte value : bytes) if (value == 0) return null;
            try {
                StandardCharsets.UTF_8.newDecoder().onMalformedInput(CodingErrorAction.REPORT)
                        .onUnmappableCharacter(CodingErrorAction.REPORT).decode(ByteBuffer.wrap(bytes));
                return "text/plain";
            } catch (java.nio.charset.CharacterCodingException ex) { return null; }
        }
        return null;
    }
    private static String sha256(Path path) throws IOException {
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            try (InputStream input = Files.newInputStream(path)) {
                byte[] buffer = new byte[8192];
                int length;
                while ((length = input.read(buffer)) != -1) digest.update(buffer, 0, length);
            }
            return HexFormat.of().formatHex(digest.digest());
        } catch (NoSuchAlgorithmException ex) { throw new IllegalStateException(ex); }
    }
    private static BusinessException invalid(String message) {
        return new BusinessException(HttpStatus.BAD_REQUEST, "ATTACHMENT_INVALID", message);
    }
    public record Stored(String fileName, String mimeType, long byteSize, String sha256, String storageKey) {}
}
