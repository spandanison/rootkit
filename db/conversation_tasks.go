package db

// ConversationTaskLink links a chat conversation to a task that Auto created
// from the operator's message. Reported is true after the result reporter
// posted the task outcome back into the conversation.
type ConversationTaskLink struct {
	ConversationID int64
	TaskID         int64
	Reported       bool
}

// LinkConversationTask records that task taskID was dispatched from convID.
// It is idempotent: an existing link keeps its reported state.
func (d *DB) LinkConversationTask(convID, taskID int64) error {
	if d == nil || convID <= 0 || taskID <= 0 {
		return nil
	}
	_, err := d.Exec(`INSERT INTO conversation_tasks(conversation_id, task_id) VALUES ($1,$2)
ON CONFLICT (conversation_id, task_id) DO NOTHING`, convID, taskID)
	return err
}

// ConversationTaskLinks returns every chat-dispatched task link, oldest first.
func (d *DB) ConversationTaskLinks() ([]ConversationTaskLink, error) {
	rows, err := d.Query(`SELECT conversation_id, task_id, reported_at IS NOT NULL
FROM conversation_tasks ORDER BY created_at, conversation_id, task_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConversationTaskLink
	for rows.Next() {
		var l ConversationTaskLink
		if err := rows.Scan(&l.ConversationID, &l.TaskID, &l.Reported); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ConversationTaskMeta is one task linked to a chat conversation.
type ConversationTaskMeta struct {
	TaskID int64
	Name   string
	Goal   string
}

// ConversationTasks returns the tasks linked to one conversation, newest first.
func (d *DB) ConversationTasks(convID int64) ([]ConversationTaskMeta, error) {
	if d == nil || convID <= 0 {
		return nil, nil
	}
	rows, err := d.Query(`SELECT ct.task_id, COALESCE(t.name,''), COALESCE(t.goal,'')
FROM conversation_tasks ct LEFT JOIN tasks t ON t.id = ct.task_id
WHERE ct.conversation_id=$1 ORDER BY ct.created_at DESC, ct.task_id DESC`, convID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ConversationTaskMeta
	for rows.Next() {
		var m ConversationTaskMeta
		if err := rows.Scan(&m.TaskID, &m.Name, &m.Goal); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkConversationTaskReported marks the task outcome as posted to the chat.
func (d *DB) MarkConversationTaskReported(convID, taskID int64) error {
	_, err := d.Exec(`UPDATE conversation_tasks SET reported_at = now() WHERE conversation_id=$1 AND task_id=$2`, convID, taskID)
	return err
}

// ClearConversationTaskReported marks the task outcome as not yet posted, so a
// task that runs again (reopened by a follow-up goal or hint) reports its next
// end too.
func (d *DB) ClearConversationTaskReported(convID, taskID int64) error {
	_, err := d.Exec(`UPDATE conversation_tasks SET reported_at = NULL WHERE conversation_id=$1 AND task_id=$2`, convID, taskID)
	return err
}
