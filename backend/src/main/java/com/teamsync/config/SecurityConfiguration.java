package com.teamsync.config;

import com.teamsync.identity.application.IdentityService;
import com.teamsync.shared.security.AccountPrincipal;
import com.teamsync.shared.security.SecurityErrors;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.boot.autoconfigure.condition.ConditionalOnWebApplication;
import org.springframework.security.config.Customizer;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.core.Authentication;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.authentication.AnonymousAuthenticationFilter;
import org.springframework.session.web.http.DefaultCookieSerializer;
import org.springframework.http.HttpMethod;
import org.springframework.web.filter.OncePerRequestFilter;
import java.io.IOException;

@Configuration
@ConditionalOnWebApplication
public class SecurityConfiguration {
    @Bean
    DefaultCookieSerializer cookieSerializer(@Value("${teamsync.secure-cookie}") boolean secure) {
        var serializer = new DefaultCookieSerializer();
        serializer.setCookieName("TEAMSYNC_SESSION");
        serializer.setUseHttpOnlyCookie(true);
        serializer.setUseSecureCookie(secure);
        serializer.setSameSite("Lax");
        return serializer;
    }
    @Bean
    SecurityFilterChain apiSecurity(HttpSecurity http, IdentityService identities,
            @Value("${teamsync.web.enabled:false}") boolean standalone) throws Exception {
        http.authorizeHttpRequests(auth -> {
                if (standalone) auth.requestMatchers(HttpMethod.GET, "/", "/index.html", "/assets/**",
                        "/favicon.ico", "/login", "/register", "/projects", "/projects/**", "/boards/projects",
                        "/work-items/mine", "/inbox", "/users", "/settings/password").permitAll();
                auth.requestMatchers(HttpMethod.POST, "/api/v1/auth/register").permitAll();
                auth.requestMatchers("/api/v1/auth/csrf", "/api/v1/auth/login", "/api/v1/system/info", "/actuator/health", "/actuator/health/**", "/error").permitAll()
                        .anyRequest().authenticated();
            })
            .headers(headers -> headers.contentSecurityPolicy(csp -> csp.policyDirectives(
                    "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")))
            .csrf(Customizer.withDefaults())
            .requestCache(cache -> cache.disable())
            .httpBasic(basic -> basic.disable())
            .formLogin(form -> form.loginProcessingUrl("/api/v1/auth/login")
                .successHandler((request, response, authentication) -> response.setStatus(204))
                .failureHandler((request, response, failure) -> SecurityErrors.write(response, 401, "INVALID_CREDENTIALS", "用户名或密码不正确")))
            .logout(logout -> logout.logoutUrl("/api/v1/auth/logout")
                .deleteCookies("TEAMSYNC_SESSION")
                .logoutSuccessHandler((request, response, authentication) -> response.setStatus(204)))
            .exceptionHandling(errors -> errors
                .authenticationEntryPoint((request, response, failure) -> SecurityErrors.write(response, 401, "UNAUTHENTICATED", "请先登录"))
                .accessDeniedHandler((request, response, failure) -> SecurityErrors.write(response, 403, "ACCESS_DENIED", "请求未获授权，请刷新后重试")))
            .addFilterAfter(new OncePerRequestFilter() {
                @Override
                protected void doFilterInternal(HttpServletRequest request, HttpServletResponse response, FilterChain chain) throws ServletException, IOException {
                    Authentication auth = SecurityContextHolder.getContext().getAuthentication();
                    if (auth != null && auth.getPrincipal() instanceof AccountPrincipal principal && !identities.isCurrentPrincipal(principal)) {
                        SecurityContextHolder.clearContext();
                        var session = request.getSession(false);
                        if (session != null) session.invalidate();
                        SecurityErrors.write(response, 401, "SESSION_REVOKED", "账号状态或密码已变更，请重新登录");
                        return;
                    }
                    chain.doFilter(request, response);
                }
            }, AnonymousAuthenticationFilter.class);
        return http.build();
    }
}
