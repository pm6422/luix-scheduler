package com.luixtech.scheduler.api;

import com.luixtech.scheduler.domain.PageResult;
import com.luixtech.scheduler.domain.enums.ExecutionStatus;
import com.luixtech.scheduler.service.ExecutionService;
import lombok.RequiredArgsConstructor;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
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

    public record LogPageResponse(
            PageResult<ExecutionService.ExecutionView> page,
            boolean hasRunning
    ) {
    }
}
