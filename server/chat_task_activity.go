package server

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/spandanison/rootkit/db"
)

// conversationTaskDTO is one task Auto dispatched from a chat conversation, as
// shown in the chat's live agent-process sidebar.
type conversationTaskDTO struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Goal           string `json:"goal"`
	Status         string `json:"status"`
	Running        bool   `json:"running"`
	CreatedAt      int64  `json:"created_at"`
	FirstRunAt     int64  `json:"first_run_at,omitempty"`
	DeadlineAt     int64  `json:"deadline_at,omitempty"`
	CompletedAt    int64  `json:"completed_at,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

// pgConversationTasks lists the tasks linked to one conversation (newest first)
// with their current runtime status. The chat sidebar polls it to show every
// agent's process for the tasks dispatched from the chat.
func (s *Server) pgConversationTasks(w http.ResponseWriter, r *http.Request) {
	pg, c, ok := s.convByID(w, r)
	if !ok {
		return
	}
	rows, err := pg.ConversationTasks(c.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	items := make([]conversationTaskDTO, 0, len(rows))
	for _, row := range rows {
		id := strconv.FormatInt(row.TaskID, 10)
		item := conversationTaskDTO{ID: id, Name: row.Name, Goal: firstLine(row.Goal, 300), Status: "missing"}
		if t, ok := s.m.Task(id); ok {
			status := s.deriveTaskStatus(t)
			item.Status = status
			item.Running = !isTerminalStatus(status)
			item.CreatedAt = t.CreatedAt
			item.FirstRunAt = t.FirstRunAt
			item.DeadlineAt = t.DeadlineAt
			item.CompletedAt = t.CompletedAt
			item.TimeoutSeconds = t.TimeoutSeconds
		}
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

// pgConversationTaskActivity returns one page of a linked task's agent activity
// (all workers: main agent, planner, workers). With ?since=N it returns the live
// tail after id N; without it, the latest page (oldest-first) for the initial
// load. Only tasks linked to this conversation can be read through it.
func (s *Server) pgConversationTaskActivity(w http.ResponseWriter, r *http.Request) {
	pg, c, ok := s.convByID(w, r)
	if !ok {
		return
	}
	taskID := strings.TrimSpace(r.URL.Query().Get("task"))
	if taskID == "" {
		writeErr(w, 400, "task is required")
		return
	}
	rows, err := pg.ConversationTasks(c.ID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	linked := false
	for _, row := range rows {
		if strconv.FormatInt(row.TaskID, 10) == taskID {
			linked = true
			break
		}
	}
	if !linked {
		writeErr(w, 404, "task is not linked to this conversation")
		return
	}
	t := s.m.ResolveTask(taskID)
	if t == nil {
		writeErr(w, 404, "task not found")
		return
	}
	since := int64(atoiDefault(r.URL.Query().Get("since"), 0))
	limit := convMessageLimit(r.URL.Query().Get("limit"), 400, 200)
	var (
		items   []db.Activity
		cursor  = since
		hasMore bool
	)
	if since > 0 {
		items, cursor, err = t.Store.ActivityListContext(r.Context(), nil, since, limit)
	} else {
		items, hasMore, err = t.Store.ActivityPage(db.ActivitySessionFilter{}, 0, limit)
		for _, a := range items {
			if a.ID > cursor {
				cursor = a.ID
			}
		}
	}
	if err != nil {
		log.Printf("[chat-task] activity conv %d task %s: %v", c.ID, taskID, err)
		writeErr(w, 500, err.Error())
		return
	}
	status := s.deriveTaskStatus(t)
	writeJSON(w, 200, map[string]any{
		"items":    activityDTOs(items),
		"cursor":   cursor,
		"has_more": hasMore,
		"status":   status,
		"running":  !isTerminalStatus(status),
	})
}
