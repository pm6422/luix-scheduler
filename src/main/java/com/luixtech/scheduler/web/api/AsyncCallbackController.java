package com.luixtech.scheduler.web.api;

import com.luixtech.scheduler.service.AsyncCallbackService;
import lombok.RequiredArgsConstructor;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

/**
 * Callback endpoint for downstream services executing {@code ExecutionMode.ASYNC_CALLBACK} jobs.
 */
@RestController
@RequestMapping("/api/callbacks")
@RequiredArgsConstructor
public class AsyncCallbackController {

    private final AsyncCallbackService asyncCallbackService;

    @PostMapping("/{runId}")
    public ResponseEntity<AsyncCallbackService.CallbackResponse> completeRun(
            @PathVariable String runId,
            @RequestHeader(value = "X-Job-Callback-Token", required = false) String callbackTokenHeader,
            @RequestHeader(value = "Authorization", required = false) String authorizationHeader,
            @RequestBody(required = false) AsyncCallbackService.CallbackPayload payload) {

        String token = extractToken(callbackTokenHeader, authorizationHeader);
        AsyncCallbackService.CallbackResponse response = asyncCallbackService.handleCallback(runId, token, payload);
        return ResponseEntity.ok(response);
    }

    private String extractToken(String callbackTokenHeader, String authorizationHeader) {
        if (callbackTokenHeader != null && !callbackTokenHeader.isBlank()) {
            return callbackTokenHeader.trim();
        }
        if (authorizationHeader != null && authorizationHeader.regionMatches(true, 0, "Bearer ", 0, 7)) {
            return authorizationHeader.substring(7).trim();
        }
        return null;
    }
}
