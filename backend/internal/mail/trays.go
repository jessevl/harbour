// @file trays.go
// @description One thread with its messages (GET /api/mail/threads/{id}): the thread row, its messages oldest first, the events made from them, and what the findings packages add (the rollup). The listings are in boxes.go.
// Used by: routes_index.go, rollup.go (SetThreadDetail).
package mail

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"harbour/internal/calendar"
	"harbour/internal/household"
)

// ThreadDetail is the answer of GET /api/mail/threads/{id}.
type ThreadDetail struct {
	Thread   ThreadView    `json:"thread"`
	Messages []MessageView `json:"messages"`
	Findings []any         `json:"findings"`
	// Events are the events made from the thread's mails that the caller sees (threadevents.go).
	Events []calendar.MailEventJSON `json:"events"`
	// AI is what Compass wrote about the thread (ai.go); absent when nothing.
	AI *ThreadAI `json:"ai,omitempty"`
}

// GetThread returns a thread and its messages. The rollup of findings is filled by the findings packages.
func (s *Service) GetThread(p *household.Person, id string) (ThreadDetail, error) {
	t, err := s.loadThread(p, id)
	if err != nil {
		return ThreadDetail{}, err
	}
	v, err := s.newViewer(p)
	if err != nil {
		return ThreadDetail{}, err
	}
	tv, err := s.threadView(v, t)
	if err != nil {
		return ThreadDetail{}, err
	}
	msgs, err := s.messageViews(v, t.Id)
	if err != nil {
		return ThreadDetail{}, err
	}
	line := []ThreadView{tv}
	s.addLines(line)
	d := ThreadDetail{Thread: line[0], Messages: msgs, Findings: []any{}, Events: s.eventsOf(p, msgs)}
	if s.threadDetail != nil {
		s.threadDetail(p, t, &d)
	}
	s.addAI(t, &d)
	return d, nil
}

// SetThreadDetail lets the findings packages add the rollup to a thread's answer.
func (s *Service) SetThreadDetail(fn func(p *household.Person, t *core.Record, d *ThreadDetail)) {
	s.threadDetail = fn
}
