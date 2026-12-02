package com.luixtech.scheduler.api;

import com.luixtech.scheduler.service.CredentialService;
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
@RequestMapping("/api/credentials")
@RequiredArgsConstructor
public class CredentialApiController {

    private final CredentialService credentialService;

    @GetMapping
    public List<CredentialService.CredentialView> list() {
        return credentialService.listAllViews();
    }

    @GetMapping("/{id}")
    public CredentialService.CredentialForm getEditForm(@PathVariable String id) {
        return credentialService.toEditForm(id);
    }

    @PostMapping
    public ResponseEntity<Void> create(@RequestBody CredentialService.CredentialForm form) {
        credentialService.create(form);
        return ResponseEntity.ok().build();
    }

    @PutMapping("/{id}")
    public ResponseEntity<Void> update(@PathVariable String id,
                                       @RequestBody CredentialService.CredentialForm form) {
        form.setId(id);
        credentialService.update(id, form);
        return ResponseEntity.ok().build();
    }

    @DeleteMapping("/{id}")
    public ResponseEntity<Void> delete(@PathVariable String id) {
        credentialService.delete(id);
        return ResponseEntity.noContent().build();
    }

    @PostMapping("/{id}/test")
    public CredentialService.CredentialTestResult test(@PathVariable String id,
                                                       @RequestBody(required = false) TestCredentialRequest request) {
        String testUrl = request != null ? request.testUrl() : null;
        return credentialService.testCredential(id, testUrl);
    }

    public record TestCredentialRequest(String testUrl) {
    }
}
