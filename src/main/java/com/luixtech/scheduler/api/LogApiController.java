package com.luixtech.scheduler.api;

import com.luixtech.scheduler.domain.PageResult;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.service.ExecutionService;
import lombok.RequiredArgsConstructor;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/logs")
@RequiredArgsConstructor
public class LogApiController {

    private final ExecutionService executionService;

    @GetMapping
    public LogPageResponse list(@RequestParam(required = false) String jobId,
                                @RequestParam(required = false) ExecutionStatus status,
                                @RequestParam(defaultValue = "0") int page,
                                @RequestParam(defaultValue = "20") int size) {
        PageResult<ExecutionService.ExecutionView> result = executionService.findPage(jobId, status, page, size);
        return new LogPageResponse(result, executionService.hasRunningExecutions());
    }

    @GetMapping("/{id}")
    public ExecutionService.ExecutionView detail(@PathVariable String id) {
        return executionService.getById(id);
    }

    @DeleteMapping("/{id}")
    public ResponseEntity<Void> delete(@PathVariable String id) {
        executionService.deleteById(id);
        return ResponseEntity.noContent().build();
    }

    @GetMapping("/cleanup/preview")
    public ExecutionService.CleanupPreview previewCleanup(
            @RequestParam(required = false) String jobId,
            @RequestParam(required = false) ExecutionStatus status,
            @RequestParam(required = false) Integer olderThanHours) {
        return executionService.previewCleanup(jobId, status, olderThanHours);
    }

    @PostMapping("/cleanup")
    public CleanupResponse cleanup(@RequestBody(required = false) CleanupRequest request) {
        String jobId = request != null ? request.jobId() : null;
        ExecutionStatus status = request != null ? request.status() : null;
        Integer olderThanHours = request != null ? request.olderThanHours() : null;
        int deleted = executionService.cleanup(jobId, status, olderThanHours);
        return new CleanupResponse(deleted);
    }

    public record LogPageResponse(
            PageResult<ExecutionService.ExecutionView> page,
            boolean hasRunning
    ) {
    }

    public record CleanupRequest(
            String jobId,
            ExecutionStatus status,
            Integer olderThanHours
    ) {
    }

    public record CleanupResponse(
            int deletedCount
    ) {
    }
}
