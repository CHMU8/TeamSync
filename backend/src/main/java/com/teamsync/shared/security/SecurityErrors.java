package com.teamsync.shared.security;

import com.teamsync.shared.api.ApiError;
import jakarta.servlet.http.HttpServletResponse;
import org.slf4j.MDC;
import tools.jackson.databind.json.JsonMapper;
import java.io.IOException;
import java.util.Map;

public final class SecurityErrors {
    private static final JsonMapper JSON = JsonMapper.builder().build();
    private SecurityErrors() {}
    public static void write(HttpServletResponse response, int status, String code, String message) throws IOException {
        response.setStatus(status);
        response.setContentType("application/json;charset=UTF-8");
        response.setHeader("Cache-Control", "no-store");
        response.getWriter().write(JSON.writeValueAsString(new ApiError(code, message, MDC.get("requestId"), Map.of())));
    }
}
