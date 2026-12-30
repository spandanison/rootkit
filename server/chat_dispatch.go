package server

import (
	"log"
	"strconv"
	"strings"

	"github.com/spandanison/rootkit/db"
)

// chatSpawnDefaultTimeoutSeconds is the task timeout Auto's spawn_task uses for
// a task dispatched from a chat when the model passes no timeout. It gives the
// autonomous run one hour to finish and report back.
const chatSpawnDefaultTimeoutSeconds = 3600

// chatTarget is one target the operator typed in a chat message. kind is the
// exact-host kind that SeedInitialGoalOperatorScope accepts: "ip" or
// "subdomain" (exact hostname).
type chatTarget struct {
	kind      string
	value     string
	targetURL string
}

// rememberChatTarget keeps the targets of the operator's latest chat
// message. Auto's spawn_task uses them to seed the task scope, so the
// authorization comes from the operator-typed message, never from the model's
// tool arguments. A message with no valid target keeps the previous one.
func (s *Server) rememberChatTarget(convID int64, msg string) {
	if s == nil || convID <= 0 || strings.TrimSpace(msg) == "" {
		return
	}
	targets := extractChatTargets(msg)
	if len(targets) == 0 {
		return
	}
	s.chatTargetMu.Lock()
	if s.chatTargets == nil {
		s.chatTargets = map[int64][]chatTarget{}
	}
	s.chatTargets[convID] = targets
	s.chatTargetMu.Unlock()
}

func (s *Server) chatTargetsFor(convID int64) []chatTarget {
	s.chatTargetMu.Lock()
	defer s.chatTargetMu.Unlock()
	return s.chatTargets[convID]
}

// seedChatTargetScopes adds the targets the operator typed in the chat to
// the spawned task as operator-approved exact-host scope rows.
func (s *Server) seedChatTargetScopes(t *Task, convID int64) {
	tgts := s.chatTargetsFor(convID)
	if t == nil || s.m == nil || s.m.Assets() == nil || len(tgts) == 0 {
		return
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil || taskID <= 0 {
		return
	}
	for _, tgt := range tgts {
		if gw := db.DomainKey(s.llmHost()); gw != "" && db.DomainKey(tgt.value) == gw {
			log.Printf("[chat-task] task %s: refusing scope for LLM gateway host %q", t.ID, tgt.value)
			continue
		}
		seeded, err := s.m.Assets().SeedInitialGoalOperatorScope(taskID, tgt.kind, tgt.value, tgt.targetURL, "target named by the operator in chat")
		if err != nil {
			log.Printf("[chat-task] task %s: chat target scope skipped: %v", t.ID, err)
			continue
		}
		if seeded {
			log.Printf("[chat-task] task %s: chat target scope seeded (%s=%s)", t.ID, tgt.kind, tgt.value)
		}
	}
}

// linkChatTask records that task t was dispatched from conversation convID and
// seeds the operator-typed chat targets as its scope.
func (s *Server) linkChatTask(convID int64, t *Task) {
	if convID <= 0 || t == nil || s.m == nil {
		return
	}
	taskID, err := strconv.ParseInt(t.ID, 10, 64)
	if err != nil || taskID <= 0 {
		return
	}
	if pg := s.m.PG(); pg != nil {
		if err := pg.LinkConversationTask(convID, taskID); err != nil {
			log.Printf("[chat-task] link conv %d task %s: %v", convID, t.ID, err)
		}
	}
	s.seedChatTargetScopes(t, convID)
}
