package com.teamsync.shared.api;

import java.util.Map;

public record ApiError(String code, String message, String requestId, Map<String, String> fields) {}
