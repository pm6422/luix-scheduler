package com.luixtech.scheduler.api;

import com.luixtech.boot.account.LuixAccountService;
import com.luixtech.boot.account.LuixAppUser;
import com.luixtech.scheduler.config.SchedulerProperties;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Test;
import org.mockito.ArgumentCaptor;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.mock.web.MockHttpServletRequest;
import org.springframework.mock.web.MockHttpServletResponse;
import org.springframework.security.core.context.SecurityContext;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.security.web.context.SecurityContextRepository;

import java.util.Map;
import java.util.Optional;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.ArgumentMatchers.any;
import static org.mockito.ArgumentMatchers.eq;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.never;
import static org.mockito.Mockito.verify;
import static org.mockito.Mockito.when;

class AuthApiControllerTest {

    @AfterEach
    void tearDown() {
        SecurityContextHolder.clearContext();
    }

    @Test
    void configReturnsOidcByDefault() {
        SchedulerProperties props = new SchedulerProperties();
        AuthApiController controller = new AuthApiController(
                props,
                mock(LuixAccountService.class),
                mock(SecurityContextRepository.class));

        AuthApiController.AuthConfigResponse config = controller.getAuthConfig();
        assertEquals("oidc", config.mode());
        assertEquals("/oauth2/authorization/passport?prompt=login", config.oidcLoginUrl());
    }

    @Test
    void configReturnsLocalWhenEnabled() {
        SchedulerProperties props = new SchedulerProperties();
        props.getAuth().setMode("local");
        AuthApiController controller = new AuthApiController(
                props,
                mock(LuixAccountService.class),
                mock(SecurityContextRepository.class));

        AuthApiController.AuthConfigResponse config = controller.getAuthConfig();
        assertEquals("local", config.mode());
        assertNull(config.oidcLoginUrl());
    }

    @Test
    void localLoginDisabledInOidcMode() {
        SchedulerProperties props = new SchedulerProperties();
        props.getAuth().setMode("oidc");
        AuthApiController controller = new AuthApiController(
                props,
                mock(LuixAccountService.class),
                mock(SecurityContextRepository.class));

        ResponseEntity<Map<String, Object>> res = controller.localLogin(
                new AuthApiController.LocalLoginRequest("admin", "secret"),
                new MockHttpServletRequest(),
                new MockHttpServletResponse());

        assertEquals(HttpStatus.NOT_FOUND, res.getStatusCode());
    }

    @Test
    void localLoginRejectsInvalidCredentials() {
        SchedulerProperties props = new SchedulerProperties();
        props.getAuth().setMode("local");
        props.getAuth().setAdminUsername("admin");
        props.getAuth().setAdminPassword("s3cr3t!");

        LuixAccountService accountService = mock(LuixAccountService.class);
        SecurityContextRepository repo = mock(SecurityContextRepository.class);
        AuthApiController controller = new AuthApiController(props, accountService, repo);

        ResponseEntity<Map<String, Object>> res = controller.localLogin(
                new AuthApiController.LocalLoginRequest("admin", "wrong"),
                new MockHttpServletRequest(),
                new MockHttpServletResponse());

        assertEquals(HttpStatus.UNAUTHORIZED, res.getStatusCode());
        verify(accountService, never()).save(any());
        verify(repo, never()).saveContext(any(), any(), any());
    }

    @Test
    void localLoginSucceedsUpsertsAdminAndPersistsSession() {
        SchedulerProperties props = new SchedulerProperties();
        props.getAuth().setMode("local");
        props.getAuth().setAdminUsername("admin");
        props.getAuth().setAdminPassword("s3cr3t!");

        LuixAccountService accountService = mock(LuixAccountService.class);
        when(accountService.findBySubject("local:admin")).thenReturn(Optional.empty());
        when(accountService.save(any())).thenAnswer(inv -> inv.getArgument(0));

        SecurityContextRepository repo = mock(SecurityContextRepository.class);
        AuthApiController controller = new AuthApiController(props, accountService, repo);

        MockHttpServletRequest req = new MockHttpServletRequest();
        MockHttpServletResponse resp = new MockHttpServletResponse();

        ResponseEntity<Map<String, Object>> res = controller.localLogin(
                new AuthApiController.LocalLoginRequest("admin", "s3cr3t!"),
                req,
                resp);

        assertEquals(HttpStatus.OK, res.getStatusCode());
        assertEquals(Boolean.TRUE, res.getBody().get("authenticated"));

        ArgumentCaptor<LuixAppUser> userCaptor = ArgumentCaptor.forClass(LuixAppUser.class);
        verify(accountService).save(userCaptor.capture());
        LuixAppUser saved = userCaptor.getValue();
        assertEquals("local:admin", saved.getOidcSub());
        assertEquals("admin", saved.getDisplayName());
        assertTrue(saved.isEnabled());
        assertTrue(saved.getRoles().contains("ROLE_ADMIN"));

        ArgumentCaptor<SecurityContext> ctxCaptor = ArgumentCaptor.forClass(SecurityContext.class);
        verify(repo).saveContext(ctxCaptor.capture(), eq(req), eq(resp));
        assertNotNull(ctxCaptor.getValue().getAuthentication());
        assertEquals("local:admin", ctxCaptor.getValue().getAuthentication().getName());
        assertTrue(ctxCaptor.getValue().getAuthentication().getAuthorities().stream()
                .anyMatch(a -> "ROLE_ADMIN".equals(a.getAuthority())));
    }
}
