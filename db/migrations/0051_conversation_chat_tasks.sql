-- Chat-dispatched tasks: one row links a conversation to a task that Auto
-- created from the operator's chat message. The result reporter marks
-- reported_at when it posts the task outcome back into the conversation.
CREATE TABLE IF NOT EXISTS conversation_tasks (
    conversation_id BIGINT NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    task_id         BIGINT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    reported_at     TIMESTAMPTZ,
    PRIMARY KEY (conversation_id, task_id)
);
CREATE INDEX IF NOT EXISTS idx_conversation_tasks_reported ON conversation_tasks(conversation_id, task_id) WHERE reported_at IS NULL;
