package com.luixtech.scheduler.api;

import com.luixtech.scheduler.service.AlertChannelService;
import lombok.RequiredArgsConstructor;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.PutMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import java.util.List;

@RestController
@RequestMapping("/api/alerts")
@RequiredArgsConstructor
public class AlertApiController {

    private final AlertChannelService alertChannelService;

    @GetMapping
    public List<AlertChannelService.AlertChannelView> list() {
        return alertChannelService.listAllViews();
    }

    @GetMapping("/{id}")
    public AlertChannelService.AlertChannelForm getEditForm(@PathVariable String id) {
        return alertChannelService.toEditForm(id);
    }

    @PostMapping
    public ResponseEntity<Void> create(@RequestBody AlertChannelService.AlertChannelForm form) {
        alertChannelService.create(form);
        return ResponseEntity.ok().build();
    }

    @PutMapping("/{id}")
    public ResponseEntity<Void> update(@PathVariable String id,
                                       @RequestBody AlertChannelService.AlertChannelForm form) {
        form.setId(id);
        alertChannelService.update(id, form);
        return ResponseEntity.ok().build();
    }

    @PostMapping("/{id}/toggle")
    public AlertChannelService.AlertChannelView toggle(@PathVariable String id) {
        return alertChannelService.toggleEnabled(id);
    }

    @PostMapping("/{id}/test")
    public AlertChannelService.TestPushResult testPush(@PathVariable String id) {
        return alertChannelService.sendTestPush(id);
    }

    @DeleteMapping("/{id}")
    public ResponseEntity<Void> delete(@PathVariable String id) {
        alertChannelService.delete(id);
        return ResponseEntity.noContent().build();
    }
}
