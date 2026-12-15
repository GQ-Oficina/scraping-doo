package repository

import (
	"fmt"
	"sync"

	"github.com/gqsoftware/scrappy-doo/internal/domain"
)

// MemoryJobStore stores asynchronous scrape job statuses safely for concurrent access.
type MemoryJobStore struct {
	mu   sync.RWMutex
	jobs map[string]domain.ScrapeJob
}

// NewMemoryJobStore creates an empty MemoryJobStore.
func NewMemoryJobStore() *MemoryJobStore {
	return &MemoryJobStore{
		jobs: make(map[string]domain.ScrapeJob),
	}
}

// Create inserts a new job into the store.
func (s *MemoryJobStore) Create(job domain.ScrapeJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.jobs[job.ID]; exists {
		return fmt.Errorf("job %s already exists", job.ID)
	}
	s.jobs[job.ID] = job
	return nil
}

// Get retrieves a copy of a job by ID.
func (s *MemoryJobStore) Get(id string) (domain.ScrapeJob, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	job, ok := s.jobs[id]
	if !ok {
		return domain.ScrapeJob{}, domain.ErrNotFound
	}
	if len(job.ItemErrors) > 0 {
		errsCopy := make([]string, len(job.ItemErrors))
		copy(errsCopy, job.ItemErrors)
		job.ItemErrors = errsCopy
	}
	if len(job.PageErrors) > 0 {
		pageErrsCopy := make([]string, len(job.PageErrors))
		copy(pageErrsCopy, job.PageErrors)
		job.PageErrors = pageErrsCopy
	}
	return job, nil
}

// Update atomically mutates a stored job.
func (s *MemoryJobStore) Update(id string, fn func(*domain.ScrapeJob)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok {
		return domain.ErrNotFound
	}
	fn(&job)
	s.jobs[id] = job
	return nil
}
