package com.teamsync.shared.security;

import org.springframework.security.core.CredentialsContainer;
import org.springframework.security.core.GrantedAuthority;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.userdetails.UserDetails;
import java.io.Serial;
import java.io.Serializable;
import java.util.Collection;
import java.util.List;

public final class AccountPrincipal implements UserDetails, CredentialsContainer, Serializable {
    @Serial private static final long serialVersionUID = 1L;
    private final String id;
    private final String username;
    private final boolean enabled;
    private final long credentialRevision;
    private transient String password;
    public AccountPrincipal(String id, String username, String password, boolean enabled, long credentialRevision) {
        this.id = id; this.username = username; this.password = password; this.enabled = enabled;
        this.credentialRevision = credentialRevision;
    }
    public String id() { return id; }
    public long credentialRevision() { return credentialRevision; }
    @Override public String getUsername() { return username; }
    @Override public String getPassword() { return password; }
    @Override public boolean isEnabled() { return enabled; }
    @Override public Collection<? extends GrantedAuthority> getAuthorities() {
        return List.of(new SimpleGrantedAuthority("ROLE_USER"));
    }
    @Override public void eraseCredentials() { password = null; }
}
