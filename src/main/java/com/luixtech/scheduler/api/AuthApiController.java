package com.luixtech.scheduler.api;

import com.luixtech.boot.account.LuixAccountService;
import com.luixtech.boot.account.LuixAppUser;
import com.luixtech.scheduler.config.SchedulerProperties;
import com.luixtech.scheduler.config.SecurityConfiguration;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.authentication.UsernamePasswordAuthenticationToken;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.core.context.SecurityContext;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.context.SecurityContextRepository;
import org.springframework.util.StringUtils;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Instant;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

@Slf4j
@RestController
@RequestMapping("/open-api/auth")
@RequiredArgsConstructor
public class AuthApiController {

    private static final String ADMIN_ROLE = "ROLE_ADMIN";
    private static final String LOCAL_SUBJECT_PREFIX = "local:";

    private final SchedulerProperties schedulerProperties;
    private final LuixAccountService luixAccountService;
    private final SecurityContextRepository securityContextRepository;

    @GetMapping("/config")
    public AuthConfigResponse getAuthConfig() {
        boolean local = schedulerProperties.getAuth().isLocal();
        String oidcLoginUrl = local
                ? null
                : "/oauth2/authorization/" + SecurityConfiguration.OIDC_REGISTRATION_ID + "?prompt=login";
        return new AuthConfigResponse(local ? "local" : "oidc", oidcLoginUrl);
    }

    @PostMapping("/login")
    public ResponseEntity<Map<String, Object>> localLogin(
            @RequestBody(required = false) LocalLoginRequest body,
            HttpServletRequest request,
            HttpServletResponse response) {
        SchedulerProperties.Auth authProps = schedulerProperties.getAuth();
        if (!authProps.isLocal()) {
            return ResponseEntity.status(HttpStatus.NOT_FOUND)
                    .body(Map.of("error", "LOCAL_AUTH_DISABLED", "message", "Local login is disabled in OIDC mode"));
        }

        String expectedUsername = StringUtils.hasText(authProps.getAdminUsername())
                ? authProps.getAdminUsername().trim()
                : "admin";
        String expectedPassword = authProps.getAdminPassword();
        if (!StringUtils.hasText(expectedPassword)) {
            return ResponseEntity.status(HttpStatus.SERVICE_UNAVAILABLE)
                    .body(Map.of("error", "LOCAL_AUTH_MISCONFIGURED", "message", "Admin password is not configured"));
        }

        String providedUsername = body != null && body.username() != null ? body.username().trim() : "";
        String providedPassword = body != null && body.password() != null ? body.password() : "";

        boolean usernameMatches = constantTimeEquals(expectedUsername, providedUsername);
        boolean passwordMatches = constantTimeEquals(expectedPassword, providedPassword);
        if (!usernameMatches || !passwordMatches) {
            log.warn("Rejected local login attempt for username '{}'", providedUsername);
            return ResponseEntity.status(HttpStatus.UNAUTHORIZED)
                    .body(Map.of("error", "INVALID_CREDENTIALS", "message", "Invalid username or password"));
        }

        String subject = LOCAL_SUBJECT_PREFIX + expectedUsername;
        upsertLocalAdmin(subject, expectedUsername);

        UsernamePasswordAuthenticationToken authentication = UsernamePasswordAuthenticationToken.authenticated(
                subject,
                null,
                List.of(new SimpleGrantedAuthority(ADMIN_ROLE)));

        SecurityContext context = SecurityContextHolder.createEmptyContext();
        context.setAuthentication(authentication);
        SecurityContextHolder.setContext(context);
        securityContextRepository.saveContext(context, request, response);

        log.info("Local admin '{}' signed in.", expectedUsername);
        return ResponseEntity.ok(Map.of("authenticated", true));
    }

    private void upsertLocalAdmin(String subject, String username) {
        Instant now = Instant.now();
        LuixAppUser user = luixAccountService.findBySubject(subject).orElseGet(() -> {
            LuixAppUser created = new LuixAppUser();
            created.setOidcSub(subject);
            created.setEmail(username + "@local");
            created.setDisplayName(username);
            created.setTimeFormatId(LuixAccountService.DEFAULT_TIME_FORMAT);
            return created;
        });

        user.setDisplayName(username);
        if (!StringUtils.hasText(user.getEmail())) {
            user.setEmail(username + "@local");
        }
        user.setEnabled(true);
        user.setLastLoginAt(now);

        Set<String> roles = new LinkedHashSet<>(user.getRoles() != null ? user.getRoles() : Set.of());
        roles.add(ADMIN_ROLE);
        user.setRoles(roles);

        luixAccountService.save(user);
    }

    static boolean constantTimeEquals(String expected, String actual) {
        if (expected == null || actual == null) {
            return false;
        }
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            byte[] a = digest.digest(expected.getBytes(StandardCharsets.UTF_8));
            byte[] b = digest.digest(actual.getBytes(StandardCharsets.UTF_8));
            return MessageDigest.isEqual(a, b);
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException("SHA-256 not available", e);
        }
    }

    public record AuthConfigResponse(String mode, String oidcLoginUrl) {
    }

    public record LocalLoginRequest(String username, String password) {
    }
}
