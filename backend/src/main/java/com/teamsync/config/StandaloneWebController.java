package com.teamsync.config;

import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.stereotype.Controller;
import org.springframework.web.bind.annotation.GetMapping;

@Controller
@ConditionalOnProperty(name = "teamsync.web.enabled", havingValue = "true")
public class StandaloneWebController {
    @GetMapping({"/", "/login", "/register", "/projects", "/projects/**", "/boards/projects",
            "/work-items/mine", "/inbox", "/users", "/settings/password"})
    public String index() { return "forward:/index.html"; }
}
