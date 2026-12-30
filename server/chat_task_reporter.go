package server

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spandanison/rootkit/db"
)

// chatTaskReporter closes the chat loop: for every task Auto dispatched from a
// chat conversation it (1) keeps a task that parked on the LLM quota moving by
// resetting the breaker and re-applying the chain, and (2) posts a result
// message (status, findings, recorded credentials) into the conversation when
// the task ends.
const (
	chatTaskReportInterval = 20 * time.Second
	chatTaskReviveCooldown = 45 * time.Second
)

type chatTaskReporter struct {
	s          *Server
	mu         sync.Mutex
	lastRevive map[string]time.Time
}

func newChatTaskReporter(s *Server) *chatTaskReporter {
	return &chatTaskReporter{s: s, lastRevive: map[string]time.Time{}}
}

// Run polls the chat-task links until ctx is cancelled.
func (r *chatTaskReporter) Run(ctx context.Context) {
	if r == nil || r.s == nil || r.s.m == nil || r.s.m.PG() == nil {
		return
	}
	tick := time.NewTicker(chatTaskReportInterval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			r.tick()
		}
	}
}

func (r *chatTaskReporter) tick() {
	pg := r.s.m.PG()
	links, err := pg.ConversationTaskLinks()
	if err != nil {
		log.Printf("[chat-task] list links: %v", err)
		return
	}
	for _, l := range links {
		t, ok := r.s.m.Task(strconv.FormatInt(l.TaskID, 10))
		if !ok {
			// The task was deleted: nothing to report.
			if !l.Reported {
				_ = pg.MarkConversationTaskReported(l.ConversationID, l.TaskID)
			}
			continue
		}
		status := r.s.deriveTaskStatus(t)
		if isTerminalStatus(status) {
			if l.Reported {
				continue
			}
			r.report(l, t, status)
			continue
		}
		// The task runs again after an earlier report (for example reopened by
		// a follow-up goal): report its next end too.
		if l.Reported {
			_ = pg.ClearConversationTaskReported(l.ConversationID, l.TaskID)
			continue
		}
		r.maybeReviveQuota(t)
	}
}

// maybeReviveQuota wakes a chat-dispatched task that parked because every LLM
// profile in its chain hit a rate limit. It resets the breaker of the chain's
// profiles and re-applies the chain, which reopens the intents blocked by
// quota (the same call the operator's "recover now" does through the console).
func (r *chatTaskReporter) maybeReviveQuota(t *Task) {
	st := t.llmStateSnapshot()
	if st.FailoverState != "chain_exhausted" {
		return
	}
	now := time.Now()
	r.mu.Lock()
	if last, ok := r.lastRevive[t.ID]; ok && now.Sub(last) < chatTaskReviveCooldown {
		r.mu.Unlock()
		return
	}
	r.lastRevive[t.ID] = now
	r.mu.Unlock()

	s := r.s
	if s.llmHealth != nil {
		if len(st.ProfileIDs) > 0 {
			for _, id := range st.ProfileIDs {
				s.llmHealth.Reset(id)
			}
		} else if s.llmHealthProfileID > 0 {
			s.llmHealth.Reset(s.llmHealthProfileID)
		}
	}
	ids := st.ProfileIDs
	active := int64(0)
	if st.ActiveID != nil {
		active = *st.ActiveID
	}
	if len(ids) == 0 && s.llmHealthProfileID > 0 {
		ids = []int64{s.llmHealthProfileID}
		active = s.llmHealthProfileID
	}
	reopened, err := s.m.ReplaceTaskLLMProfiles(t.ID, ids, active)
	if err != nil {
		log.Printf("[chat-task] revive task #%s: %v", t.ID, err)
		return
	}
	t.Notify()
	go s.reconcileConcurrency()
	log.Printf("[chat-task] revived task #%s after quota park (reopened %d intents)", t.ID, reopened)
}

func (r *chatTaskReporter) report(l db.ConversationTaskLink, t *Task, status string) {
	pg := r.s.m.PG()
	text := r.buildReport(l.TaskID, t, status)
	if _, err := pg.AppendConvActivity(l.ConversationID, db.Activity{
		Worker: "auto", Kind: "text", Summary: firstLine(text, 200), Detail: text,
	}); err != nil {
		log.Printf("[chat-task] post result for conv %d task %d: %v", l.ConversationID, l.TaskID, err)
		return
	}
	_ = pg.TouchConversation(l.ConversationID)
	_ = pg.MarkConversationTaskReported(l.ConversationID, l.TaskID)
}

func (r *chatTaskReporter) buildReport(taskID int64, t *Task, status string) string {
	pg := r.s.m.PG()
	var b strings.Builder
	fmt.Fprintf(&b, "**Task #%s ended: %s**", t.ID, status)
	title := strings.TrimSpace(t.Name)
	if title == "" {
		title = strings.TrimSpace(t.Description)
	}
	if title != "" {
		fmt.Fprintf(&b, "\nTask: %s", firstLine(title, 200))
	}
	if st := t.llmStateSnapshot(); st.FailoverState == "chain_exhausted" {
		b.WriteString("\nLLM state: chain exhausted (all profiles in the chain were rate-limited).")
	}

	findings, err := pg.ListFindingsFiltered(db.FindingFilter{TaskID: t.ID}, 50)
	if err != nil {
		log.Printf("[chat-task] list findings for task %d: %v", taskID, err)
		b.WriteString("\n\nFindings: could not be read from the database.")
	} else if len(findings) == 0 {
		b.WriteString("\n\nFindings: none recorded.")
	} else {
		fmt.Fprintf(&b, "\n\nFindings (%d):", len(findings))
		for i, f := range findings {
			name := f.Name
			if name == "" {
				name = f.VulnClass
			}
			fmt.Fprintf(&b, "\n%d. [%s] %s (status: %s) — %s", i+1, f.Severity, firstLine(name, 160), f.Status, firstLine(f.Summary, 220))
		}
	}

	creds, err := pg.TaskCredentials(taskID)
	if err != nil {
		log.Printf("[chat-task] list credentials for task %d: %v", taskID, err)
	} else if len(creds) > 0 {
		b.WriteString("\n\nCredentials recorded:")
		for _, c := range creds {
			if c.Password != "" {
				fmt.Fprintf(&b, "\n- %s — username: %s | password: %s", c.Domain, c.Username, c.Password)
			} else {
				fmt.Fprintf(&b, "\n- %s — username: %s (no password recorded)", c.Domain, c.Username)
			}
		}
	} else {
		b.WriteString("\n\nCredentials: none recorded.")
	}
	b.WriteString("\n\nReply in this chat to continue (add a hint or a goal for this task), or give a new target.")
	return b.String()
}
