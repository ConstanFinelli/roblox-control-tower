package social

import (
	"context"
	"log"
	"time"
)

// StartSchedulerWorker polls SQLite periodically for due worker-scheduled posts
// (such as TikTok Direct Posts or scheduled TikTok Inbox uploads) and executes them.
func (s *Service) StartSchedulerWorker(ctx context.Context, interval time.Duration, onChange func(projectID string)) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	log.Printf("[social-scheduler] worker started (interval=%s)", interval)

	// Run one initial sweep shortly after startup.
	select {
	case <-ctx.Done():
		return
	case <-time.After(3 * time.Second):
		s.RunDueScheduledPosts(ctx, onChange)
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Printf("[social-scheduler] worker stopped")
			return
		case <-ticker.C:
			s.RunDueScheduledPosts(ctx, onChange)
		}
	}
}

// RunDueScheduledPosts executes all currently due worker-scheduled posts once.
func (s *Service) RunDueScheduledPosts(ctx context.Context, onChange func(projectID string)) int {
	due, err := s.store.ListDueScheduledPosts(time.Now().UTC())
	if err != nil {
		log.Printf("[social-scheduler] query due posts error: %v", err)
		return 0
	}
	processed := 0
	for _, post := range due {
		if ctx.Err() != nil {
			break
		}
		log.Printf("[social-scheduler] executing scheduled post #%d (%s / %s)", post.ID, post.Platform, post.PublishMode)
		execCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		if err := s.ExecutePost(execCtx, post.ID, onChange); err != nil {
			log.Printf("[social-scheduler] post #%d failed: %v", post.ID, err)
		}
		cancel()
		processed++
	}
	return processed
}
