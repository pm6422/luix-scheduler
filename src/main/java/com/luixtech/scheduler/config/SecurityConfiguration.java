package com.luixtech.scheduler.config;

import com.luixtech.boot.account.LuixAccountService;
import com.luixtech.boot.account.LuixAppUser;
import com.luixtech.boot.oidc.PassportOidcUserService;
import com.luixtech.boot.oidc.PassportSecurityConfigurer;
import lombok.RequiredArgsConstructor;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.annotation.Order;
import org.springframework.http.HttpMethod;
import org.springframework.security.config.annotation.web.builders.HttpSecurity;
import org.springframework.security.config.annotation.web.configuration.EnableWebSecurity;
import org.springframework.security.oauth2.client.registration.ClientRegistrationRepository;
import org.springframework.security.web.SecurityFilterChain;

@Configuration
@EnableWebSecurity
@RequiredArgsConstructor
public class SecurityConfiguration {

    private final SchedulerProperties schedulerProperties;
    private final ClientRegistrationRepository clientRegistrationRepository;
    private final PassportOidcUserService<LuixAppUser> oidcUserService;
    private final LuixAccountService luixAccountService;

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
    public SecurityFilterChain securityFilterChain(HttpSecurity http) throws Exception {
        String appUrl = schedulerProperties.getUrl().getAppUrl();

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

        http.authorizeHttpRequests(auth -> auth
                .requestMatchers("/oauth2/**", "/login/oauth2/**").permitAll()
                .requestMatchers("/open-api/accounts/**").permitAll()
                .requestMatchers("/assets/**", "/images/**", "/favicon.ico", "/favicon.svg").permitAll()
                .requestMatchers("/actuator/health", "/actuator/info").permitAll()
                .requestMatchers("/actuator/**").authenticated()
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
                // All remaining backend API endpoints require authentication (ADMIN & VIEWER)
                .requestMatchers("/api/**").authenticated()
                // SPA entry & client-side routes (UI handles auth/role gating; APIs enforce security)
                .requestMatchers(HttpMethod.GET, "/**").permitAll()
                .anyRequest().authenticated());

        return http.build();
    }
}
