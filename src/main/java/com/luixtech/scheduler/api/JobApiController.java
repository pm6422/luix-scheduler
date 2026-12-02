package com.luixtech.scheduler.api;

import com.luixtech.scheduler.engine.CronScheduleHelper;
import com.luixtech.scheduler.service.JobService;
import lombok.RequiredArgsConstructor;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RequestParam;
import org.springframework.web.bind.annotation.RestController;

import java.time.ZonedDateTime;
import java.time.format.DateTimeFormatter;
import java.util.List;

@RestController
@RequestMapping("/api/jobs")
@RequiredArgsConstructor
public class JobApiController {

    private static final DateTimeFormatter PREVIEW_FMT = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm:ss");

    private final JobService jobService;

    @GetMapping
    public List<JobService.JobView> list(@RequestParam(required = false) String group,
                                         @RequestParam(required = false) String q) {
        return jobService.listJobs(group, q);
    }

    @GetMapping("/groups")
    public List<String> groups() {
        return jobService.listProjectGroups();
    }

    @GetMapping("/{id}")
    public JobService.JobForm getEditForm(@PathVariable String id) {
        return jobService.toEditForm(id);
    }

    @PostMapping
    public ResponseEntity<Void> create(@RequestBody JobService.JobForm form) {
        jobService.create(form);
        return ResponseEntity.ok().build();
    }

    @PutMapping("/{id}")
    public ResponseEntity<Void> update(@PathVariable String id, @RequestBody JobService.JobForm form) {
        form.setId(id);
        jobService.update(id, form);
        return ResponseEntity.ok().build();
    }

    @PostMapping("/{id}/toggle")
    public JobService.JobView toggle(@PathVariable String id) {
        return jobService.toggleEnabled(id);
    }

    @PostMapping("/{id}/run")
    public TriggerResponse triggerNow(@PathVariable String id) {
        JobService.JobView view = jobService.getJobView(id);
        String runId = jobService.triggerNow(id);
        return new TriggerResponse(runId, view.job().getName());
    }

    @DeleteMapping("/{id}")
    public ResponseEntity<Void> delete(@PathVariable String id) {
        jobService.delete(id);
        return ResponseEntity.noContent().build();
    }

    @PostMapping("/cron-preview")
    public CronPreviewResponse previewCron(@RequestBody CronPreviewRequest request) {
        try {
            List<ZonedDateTime> runs = CronScheduleHelper.previewNextRuns(request.cronExpr(), request.timezone(), 5);
            List<String> formatted = runs.stream().map(PREVIEW_FMT::format).toList();
            return new CronPreviewResponse(formatted, null);
        } catch (Exception e) {
            return new CronPreviewResponse(List.of(), e.getMessage());
        }
    }

    public record TriggerResponse(String runId, String jobName) {
    }

    public record CronPreviewRequest(String cronExpr, String timezone) {
    }

    public record CronPreviewResponse(List<String> nextRuns, String error) {
    }
}
