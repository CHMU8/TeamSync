package com.teamsync;

import com.teamsync.shared.security.AccountPrincipal;
import org.junit.jupiter.api.Test;
import java.io.*;
import java.nio.charset.StandardCharsets;
import static org.assertj.core.api.Assertions.assertThat;

class PrincipalSerializationTest {
    @Test void databaseBackedSessionsMustNotPersistPasswordHashes() throws Exception {
        var principal = new AccountPrincipal("user-id", "alice", "sensitive-password-hash", true, 3);
        var bytes = new ByteArrayOutputStream();
        try (var stream = new ObjectOutputStream(bytes)) { stream.writeObject(principal); }
        assertThat(bytes.toString(StandardCharsets.ISO_8859_1)).doesNotContain("sensitive-password-hash");
        try (var stream = new ObjectInputStream(new ByteArrayInputStream(bytes.toByteArray()))) {
            var restored = (AccountPrincipal) stream.readObject();
            assertThat(restored.id()).isEqualTo("user-id");
            assertThat(restored.credentialRevision()).isEqualTo(3);
            assertThat(restored.getPassword()).isNull();
        }
    }
}
