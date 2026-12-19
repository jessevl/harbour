// @file retry.go
// @description The care-notify job: a push that the service answered 429 or 5xx is tried again with the job queue's backoff, to the one subscription it failed for.
// Used by: send.go (queueRetry), routes.go (RegisterJobs).
//
// A retry's target is the subscription and a hash of the whole payload: the queue keeps one pending job per target, so
// the same notice failing twice is retried once, and two different notices are each retried.
package push

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"harbour/internal/jobs"
)

type retryPayload struct {
	Message []byte `json:"message"`
	Urgent  bool   `json:"urgent"`
}

// queueRetry enqueues the retry. Without a job manager (tests) nothing is queued.
func (s *Service) queueRetry(ctx context.Context, sub Subscription, pl []byte, urgent bool) {
	m := jobs.Get(s.app)
	if m == nil {
		return
	}
	raw, err := json.Marshal(retryPayload{Message: pl, Urgent: urgent})
	if err != nil {
		return
	}
	_, err = m.EnqueueSpec(ctx, jobs.Spec{Type: RetryJob, Target: retryTarget(sub.ID, pl), Owner: sub.User, Payload: string(raw), RunAfter: s.opts.Now().Add(30e9)})
	if err != nil {
		s.app.Logger().Warn("push: cannot queue a retry", "error", err)
	}
}

// retryTarget is the job's target: the subscription id, a colon and the SHA-256 of the payload (64 hex digits).
func retryTarget(subID string, pl []byte) string {
	sum := sha256.Sum256(pl)
	return subID + ":" + hex.EncodeToString(sum[:])
}

// retryJob sends the payload again. A retry that fails again returns an error, so the queue backs off.
func (s *Service) retryJob(ctx context.Context, job jobs.Job) error {
	var p retryPayload
	if err := json.Unmarshal([]byte(job.Payload), &p); err != nil {
		return nil // nothing to retry
	}
	id, _, _ := strings.Cut(job.Target, ":")
	sub, err := s.subscriptionByID(id)
	if err != nil {
		return nil // the subscription is gone
	}
	if s.send(ctx, *sub, p.Message, p.Urgent) == retry {
		return fmt.Errorf("push: the push service is not answering for %s", sub.ID)
	}
	return nil
}
