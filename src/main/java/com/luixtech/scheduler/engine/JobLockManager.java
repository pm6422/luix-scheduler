package com.luixtech.scheduler.engine;

import org.springframework.stereotype.Component;

import java.util.concurrent.ConcurrentHashMap;

/**
 * In-memory re-entry lock manager for single-instance deployment.
 */
@Component
public class JobLockManager {

    private final ConcurrentHashMap<String, String> activeLocks = new ConcurrentHashMap<>();

    public boolean tryAcquire(String jobId, String runId) {
        return activeLocks.putIfAbsent(jobId, runId) == null;
    }

    public void release(String jobId, String runId) {
        activeLocks.remove(jobId, runId);
    }

    public void replaceOwner(String jobId, String oldRunId, String newRunId) {
        activeLocks.replace(jobId, oldRunId, newRunId);
    }

    public boolean isRunning(String jobId) {
        return activeLocks.containsKey(jobId);
    }

    public int activeCount() {
        return activeLocks.size();
    }
}
