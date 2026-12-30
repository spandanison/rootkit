"use client";

import * as React from "react";

import { ActivityIcon } from "lucide-react";

import { Transcript } from "@/components/transcript";
import { Badge } from "@/components/ui/badge";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Spinner } from "@/components/ui/spinner";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import type { Activity, ConversationTaskSummary } from "@/lib/types";
import { cn } from "@/lib/utils";

// Chat-side live process panel: shows every agent's steps (main agent, planner,
// workers — tool calls, commands and results) for the tasks Auto dispatched from
// this conversation. It polls the linked tasks and follows the running one.

function formatDuration(totalSeconds: number): string {
  const s = Math.max(0, Math.floor(totalSeconds));
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = s % 60;
  if (h > 0) return `${h}h ${String(m).padStart(2, "0")}m`;
  if (m > 0) return `${m}m ${String(sec).padStart(2, "0")}s`;
  return `${sec}s`;
}

// TaskTimer is the approximate completion timer: how long the task has run, how
// long it may still run (up to its time limit), and a progress bar. It ticks every
// second while the task is running so the wait stays visible and alive.
function TaskTimer({ task }: { task: ConversationTaskSummary }) {
  const [now, setNow] = React.useState(() => Math.floor(Date.now() / 1000));
  React.useEffect(() => {
    if (!task.running && task.completed_at) return;
    const id = setInterval(() => setNow(Math.floor(Date.now() / 1000)), 1000);
    return () => clearInterval(id);
  }, [task.running, task.completed_at]);

  const start = task.first_run_at || task.created_at;
  const end = task.completed_at || now;
  const elapsed = Math.max(0, end - start);
  const total = task.timeout_seconds ?? 0;
  const hasLimit = total > 0;
  const remaining = hasLimit && task.deadline_at ? task.deadline_at - now : 0;
  const progress = hasLimit ? Math.min(1, Math.max(0, elapsed / total)) : 0;
  const almostDone = task.running && hasLimit && remaining <= 120;
  const barTone = almostDone ? "bg-amber-500" : "bg-primary";

  if (!task.running) {
    const label = task.status === "timeout" ? t("Time limit reached after {time}", { time: formatDuration(elapsed) }) : t("Finished in {time}", { time: formatDuration(elapsed) });
    return (
      <div className="flex items-center gap-1.5 text-xs text-muted-foreground">
        <span className="size-1.5 shrink-0 rounded-full bg-emerald-500" />
        <span className="min-w-0 truncate">{label}</span>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex min-w-0 items-baseline justify-between gap-2">
        {hasLimit ? (
          <span className="min-w-0 truncate text-xs">
            <span className="text-muted-foreground">{almostDone ? t("Finishing up") : t("About")} </span>
            <span className={cn("font-semibold tabular-nums", almostDone ? "text-amber-500" : "text-primary")}>
              {remaining > 0 ? formatDuration(remaining) : t("wrapping up")}
            </span>
            {remaining > 0 && <span className="text-muted-foreground"> {t("left")}</span>}
          </span>
        ) : (
          <span className="min-w-0 truncate text-xs text-muted-foreground">{t("No time limit")}</span>
        )}
        <span className="shrink-0 text-[11px] text-muted-foreground tabular-nums">
          {hasLimit ? t("{elapsed} of {total}", { elapsed: formatDuration(elapsed), total: formatDuration(total) }) : formatDuration(elapsed)}
        </span>
      </div>
      {hasLimit && (
        <div
          className="h-1.5 w-full overflow-hidden rounded-full bg-muted"
          role="progressbar"
          aria-label={t("Task time progress")}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.round(progress * 100)}
        >
          <div
            className={cn("h-full rounded-full transition-[width] duration-1000 ease-linear", barTone)}
            style={{ width: `${Math.max(2, progress * 100)}%` }}
          />
        </div>
      )}
    </div>
  );
}

const TASK_POLL_MS = 2500;
const STEP_POLL_RUNNING_MS = 1500;
const STEP_POLL_IDLE_MS = 4000;
const INITIAL_STEPS = 200;
const MAX_STEPS = 400;

export function ChatAgentActivity({ conversationId }: { conversationId: number }) {
  const [tasks, setTasks] = React.useState<ConversationTaskSummary[]>([]);
  const [taskId, setTaskId] = React.useState<string | null>(null);
  const [steps, setSteps] = React.useState<Activity[]>([]);
  const [running, setRunning] = React.useState(false);
  const listRef = React.useRef<HTMLDivElement>(null);

  // Poll the tasks Auto dispatched from this conversation.
  React.useEffect(() => {
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    const tick = async () => {
      try {
        const items = await api.conversationTasks(conversationId);
        if (live) setTasks(items);
      } catch {
        // transient — keep polling
      } finally {
        if (live) timer = setTimeout(() => void tick(), TASK_POLL_MS);
      }
    };
    void tick();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [conversationId]);

  // Follow the running task, else the newest linked task.
  React.useEffect(() => {
    setTaskId((current) => {
      if (tasks.length === 0) return null;
      if (current && tasks.some((task) => task.id === current)) return current;
      return (tasks.find((task) => task.running) ?? tasks[0]).id;
    });
  }, [tasks]);

  // Poll the selected task's activity: latest page first, then the live tail.
  React.useEffect(() => {
    if (!taskId) {
      setSteps([]);
      setRunning(false);
      return;
    }
    let live = true;
    let timer: ReturnType<typeof setTimeout>;
    let cursor = 0;
    let initial = true;
    setSteps([]);
    setRunning(true);
    const tick = async () => {
      let delay = STEP_POLL_IDLE_MS;
      try {
        const r = await api.conversationTaskActivity(
          conversationId,
          taskId,
          initial ? { limit: INITIAL_STEPS } : { since: cursor, limit: MAX_STEPS },
        );
        if (!live) return;
        const first = initial;
        initial = false;
        if (first) {
          setSteps(r.items);
          cursor = r.cursor;
        } else {
          if (r.items.length > 0) {
            setSteps((prev) => {
              const bySeq = new Map(prev.map((a) => [a.seq, a]));
              for (const a of r.items) bySeq.set(a.seq, a);
              return [...bySeq.values()]
                .sort((a, b) => a.seq - b.seq)
                .slice(-MAX_STEPS);
            });
          }
          cursor = Math.max(cursor, r.cursor);
          if (r.items.length >= MAX_STEPS) delay = 0; // keep draining a long backlog
        }
        setRunning(r.running);
        if (r.running) delay = STEP_POLL_RUNNING_MS;
      } catch {
        // transient — keep polling
      } finally {
        if (live) timer = setTimeout(() => void tick(), delay);
      }
    };
    void tick();
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [conversationId, taskId]);

  // Keep the newest step in view.
  const lastSeq = steps.length > 0 ? steps[steps.length - 1].seq : 0;
  React.useEffect(() => {
    const vp = listRef.current?.closest('[data-slot="scroll-area-viewport"]') as HTMLElement | null;
    if (vp) vp.scrollTop = vp.scrollHeight;
  }, [lastSeq]);

  const fetchDetail = React.useCallback(
    (seq: number) => api.activityDetail(seq, taskId ?? undefined).then((r) => r.detail ?? ""),
    [taskId],
  );

  if (tasks.length === 0) return null;

  const selectedTask = tasks.find((task) => task.id === taskId) ?? null;
  const live = running || selectedTask?.running === true;

  return (
    <aside className="bg-card hidden w-[22rem] min-w-0 flex-col overflow-hidden rounded-xl border xl:flex">
      <div className="flex min-w-0 flex-col gap-2 border-b p-3">
        <div className="flex min-w-0 items-center gap-2">
          <ActivityIcon className="text-primary size-4 shrink-0" />
          <span className="min-w-0 flex-1 truncate text-sm font-medium">{t("Agent process")}</span>
          {live && <Spinner className="size-3.5 shrink-0" aria-hidden="true" />}
          {selectedTask && (
            <Badge variant="secondary" className="shrink-0 text-[10px] uppercase">
              {selectedTask.status || t("unknown")}
            </Badge>
          )}
        </div>
        {tasks.length > 1 ? (
          <Select value={taskId ?? undefined} onValueChange={setTaskId}>
            <SelectTrigger size="sm" className="w-full" aria-label={t("Select a task")}>
              <SelectValue placeholder={t("Select a task")} />
            </SelectTrigger>
            <SelectContent>
              {tasks.map((task) => (
                <SelectItem key={task.id} value={task.id}>
                  #{task.id} · {task.name || task.goal || t("Task")}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        ) : selectedTask ? (
          <p className="text-muted-foreground min-w-0 truncate text-xs" title={selectedTask.goal}>
            #{selectedTask.id} · {selectedTask.name || selectedTask.goal || t("Task")}
          </p>
        ) : null}
        {selectedTask ? <TaskTimer task={selectedTask} /> : null}
      </div>
      <ScrollArea type="auto" className="min-h-0 min-w-0 flex-1 [&_[data-slot=scroll-area-viewport]>div]:block!">
        <div ref={listRef} className="min-w-0 px-3 py-2">
          {steps.length === 0 ? (
            <p className="text-muted-foreground py-6 text-center text-xs">
              {live ? t("Waiting for the first agent step…") : t("No agent steps recorded.")}
            </p>
          ) : (
            <Transcript activity={steps} live={live} taskId={taskId ?? undefined} fetchDetail={fetchDetail} />
          )}
        </div>
      </ScrollArea>
    </aside>
  );
}
