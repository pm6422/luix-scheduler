package com.luixtech.scheduler.config;

import com.luixtech.boot.account.LuixAccountService;
import com.luixtech.boot.account.LuixAppUser;
import com.luixtech.boot.oidc.PassportOidcSupport;
import com.luixtech.boot.oidc.PassportOidcUserService;
import com.luixtech.boot.oidc.PassportSecurityConfigurer;
import lombok.RequiredArgsConstructor;
import lombok.extern.slf4j.Slf4j;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.oauth2.client.registration.ClientRegistration;
import org.springframework.security.oauth2.client.registration.ClientRegistrationRepository;
import org.springframework.security.oauth2.client.registration.ClientRegistrations;
import org.springframework.security.oauth2.client.registration.InMemoryClientRegistrationRepository;
import org.springframework.security.web.SecurityFilterChain;
import org.springframework.security.web.context.HttpSessionSecurityContextRepository;
import org.springframework.security.web.context.SecurityContextRepository;
import org.springframework.util.StringUtils;

@Slf4j
@Configuration
@EnableWebSecurity
@RequiredArgsConstructor
public class SecurityConfiguration {

    public static final String OIDC_REGISTRATION_ID = "passport";

    private final SchedulerProperties schedulerProperties;
    private final ObjectProvider<ClientRegistrationRepository> clientRegistrationRepositoryProvider;
    private final ObjectProvider<PassportOidcUserService<LuixAppUser>> oidcUserServiceProvider;
    private final LuixAccountService luixAccountService;

    @Bean
    public SecurityContextRepository securityContextRepository() {
        return new HttpSessionSecurityContextRepository();
    }

    @Bean
    @ConditionalOnProperty(prefix = "application.auth", name = "mode", havingValue = "oidc", matchIfMissing = true)
    public ClientRegistrationRepository clientRegistrationRepository() {
        SchedulerProperties.Oidc oidc = schedulerProperties.getAuth().getOidc();
        if (!StringUtils.hasText(oidc.getIssuerUri())) {
            throw new IllegalStateException(
                    "PASSPORT_ISSUER_URI must be configured when AUTH_MODE=oidc (or set AUTH_MODE=local for standalone mode)");
        }
        if (!StringUtils.hasText(oidc.getClientId())) {
            throw new IllegalStateException(
                    "PASSPORT_CLIENT_ID must be configured when AUTH_MODE=oidc (or set AUTH_MODE=local for standalone mode)");
        }

        ClientRegistration.Builder builder = ClientRegistrations.fromIssuerLocation(oidc.getIssuerUri().trim())
                .registrationId(OIDC_REGISTRATION_ID)
                .clientId(oidc.getClientId().trim())
                .clientSecret(oidc.getClientSecret() != null ? oidc.getClientSecret().trim() : "")
                .clientName(StringUtils.hasText(oidc.getClientName()) ? oidc.getClientName().trim() : "OIDC SSO")
                .scope("openid", "profile", "email");

        if (StringUtils.hasText(oidc.getRedirectUri())) {
            builder.redirectUri(oidc.getRedirectUri().trim());
        }

        return new InMemoryClientRegistrationRepository(builder.build());
    }

    @Bean
    @Order(1)
    public SecurityFilterChain staticResourcesFilterChain(HttpSecurity http) throws Exception {
        http
                .securityMatcher("/assets/**", "/images/**", "/favicon.ico", "/favicon.svg")
                .authorizeHttpRequests(auth -> auth.anyRequest().permitAll())
                .headers(headers -> headers.cacheControl(cache -> cache.disable()));
        return http.build();
    }

    @Bean
    @Order(2)
    public SecurityFilterChain securityFilterChain(
            HttpSecurity http,
            SecurityContextRepository securityContextRepository) throws Exception {
        if (schedulerProperties.getAuth().isLocal()) {
            configureLocalSecurity(http, securityContextRepository);
        } else {
            configureOidcSecurity(http);
        }

        http.authorizeHttpRequests(auth -> auth
                .requestMatchers("/oauth2/**", "/login/oauth2/**").permitAll()
                .requestMatchers("/open-api/accounts/**", "/open-api/auth/**").permitAll()
                .requestMatchers("/assets/**", "/images/**", "/favicon.ico", "/favicon.svg").permitAll()
                .requestMatchers("/api/callbacks/**").permitAll()
                // Admin-only management & write API endpoints
                .requestMatchers("/api/users", "/api/users/**").hasRole("ADMIN")
                .requestMatchers("/api/credentials", "/api/credentials/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.POST, "/api/jobs", "/api/jobs/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.PUT, "/api/jobs/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.DELETE, "/api/jobs/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.POST, "/api/alerts", "/api/alerts/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.PUT, "/api/alerts/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.DELETE, "/api/alerts/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.GET, "/api/logs/cleanup/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.POST, "/api/logs/**").hasRole("ADMIN")
                .requestMatchers(HttpMethod.DELETE, "/api/logs/**").hasRole("ADMIN")
                // All remaining backend API endpoints require authentication (ADMIN & VIEWER)
                .requestMatchers("/api/**").authenticated()
                // SPA entry & client-side routes (UI handles auth/role gating; APIs enforce security)
                .requestMatchers(HttpMethod.GET, "/**").permitAll()
                .anyRequest().authenticated());

        return http.build();
    }

    private void configureLocalSecurity(
            HttpSecurity http,
            SecurityContextRepository securityContextRepository) throws Exception {
        SchedulerProperties.Auth authProps = schedulerProperties.getAuth();
        if (!StringUtils.hasText(authProps.getAdminPassword())) {
            throw new IllegalStateException("ADMIN_PASSWORD must be configured when AUTH_MODE=local");
        }
        String adminUser = StringUtils.hasText(authProps.getAdminUsername())
                ? authProps.getAdminUsername().trim()
                : "admin";
        log.info("Authentication mode: LOCAL (standalone single-admin user '{}')", adminUser);

        http
                .csrf(csrf -> csrf.disable())
                .securityContext(sc -> sc.securityContextRepository(securityContextRepository))
                .exceptionHandling(ex -> ex
                        .authenticationEntryPoint(
                                PassportOidcSupport.jsonOrRedirectAuthenticationEntryPoint("/", "/api/"))
                        .accessDeniedHandler(
                                PassportOidcSupport.jsonOrRedirectAccessDeniedHandler("/", "/api/")))
                .logout(logout -> logout
                        .logoutUrl("/logout")
                        .logoutSuccessUrl("/")
                        .invalidateHttpSession(true)
                        .deleteCookies("SESSION", "JSESSIONID"));
    }

    private void configureOidcSecurity(HttpSecurity http) throws Exception {
        String appUrl = schedulerProperties.getUrl().getAppUrl();
        ClientRegistrationRepository clientRegistrationRepository = clientRegistrationRepositoryProvider.getObject();
        PassportOidcUserService<LuixAppUser> oidcUserService = oidcUserServiceProvider.getObject();
        log.info("Authentication mode: OIDC (registration '{}')", OIDC_REGISTRATION_ID);

        PassportSecurityConfigurer.builder(
                        clientRegistrationRepository,
                        luixAccountService,
                        oidcUserService,
                        appUrl)
                .apiPrefixes("/api/")
                .unauthenticatedRedirectUrl("/")
                .accessDeniedRedirectUrl("/")
                .failureErrorCode("auth_failed")
                .deleteCookies("SESSION", "JSESSIONID")
                .apply(http);
    }
}
