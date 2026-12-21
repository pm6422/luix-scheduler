package engine

import "sync"

// LockManager prevents overlapping runs of the same job on a single instance.
// For multi-instance deployments this interface can be swapped with PostgreSQL advisory locks or Redis.
type LockManager struct {
	mu     sync.Mutex
	active map[string]string
}

func NewLockManager() *LockManager {
	return &LockManager{
		active: make(map[string]string),
	}
}

func (m *LockManager) TryAcquire(jobID, runID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.active[jobID]; exists {
		return false
	}
	m.active[jobID] = runID
	return true
}

func (m *LockManager) Release(jobID, runID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.active[jobID]; ok && cur == runID {
		delete(m.active, jobID)
	}
}

func (m *LockManager) ReplaceOwner(jobID, oldRunID, newRunID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.active[jobID]; ok && cur == oldRunID {
		m.active[jobID] = newRunID
	}
}

func (m *LockManager) IsRunning(jobID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.active[jobID]
	return ok
}

func (m *LockManager) ActiveCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active)
}
