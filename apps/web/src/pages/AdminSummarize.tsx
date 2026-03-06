import { useState, useCallback, useEffect } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";

const TEMPORAL_UI_BASE = "http://localhost:8233";
const STORAGE_KEY = "admin_summarize_active_run";

interface SummaryResponse {
  summary_run_id: string;
  status: string;
  workflow_id: string;
}

interface SummaryRunStatus {
  summary_run_id: string;
  target_term: number;
  target_session_number: number;
  mode: string;
  status: string;
  current_stage?: string;
  total_chunks?: number;
  completed_chunks: number;
  error?: string;
  started_at?: string;
  finished_at?: string;
}

interface ActiveRun {
  summary_run_id: string;
  workflow_id: string;
  session_number: number;
  term_number: number;
  mode: string;
}

const STAGES = [
  { key: "prepare_workspace", label: "Prepare Workspace" },
  { key: "summarize_chunks", label: "Summarize Chunks" },
  { key: "merge_days", label: "Merge Days" },
  { key: "merge_session", label: "Merge Session" },
  { key: "persist", label: "Persist Results" },
] as const;

function loadActiveRun(): ActiveRun | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

function saveActiveRun(run: ActiveRun) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(run));
}

function clearActiveRun() {
  localStorage.removeItem(STORAGE_KEY);
}

async function startSummarize(
  sessionNumber: number,
  termNumber: number,
  mode: string,
): Promise<SummaryResponse> {
  const res = await fetch(`/v1/summarize/sessions/${sessionNumber}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ term_number: termNumber, mode }),
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || `HTTP ${res.status}`);
  }
  return res.json();
}

async function fetchRunStatus(runId: string): Promise<SummaryRunStatus> {
  const res = await fetch(`/v1/summarize/runs/${runId}`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

const TERMINAL_STATUSES = ["completed", "failed"];

function isNotFoundError(error: unknown) {
  return error instanceof Error && error.message.includes("HTTP 404");
}

export function AdminSummarizePage() {
  const [sessionNumber, setSessionNumber] = useState(1);
  const [termNumber, setTermNumber] = useState(9);
  const [mode, setMode] = useState<"full" | "test">("test");
  const [activeRun, setActiveRun] = useState<ActiveRun | null>(loadActiveRun);

  const isRunning = activeRun != null;
  const runId = activeRun?.summary_run_id;

  const statusQuery = useQuery({
    queryKey: ["summary-run", runId],
    queryFn: () => fetchRunStatus(runId!),
    enabled: !!runId,
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      if (status && TERMINAL_STATUSES.includes(status)) return false;
      return 3000;
    },
  });

  const handleDismiss = useCallback(() => {
    clearActiveRun();
    setActiveRun(null);
  }, []);

  useEffect(() => {
    if (
      activeRun &&
      statusQuery.isError &&
      isNotFoundError(statusQuery.error)
    ) {
      handleDismiss();
    }
  }, [activeRun, handleDismiss, statusQuery.error, statusQuery.isError]);

  const mutation = useMutation({
    mutationFn: () => startSummarize(sessionNumber, termNumber, mode),
    onSuccess: (data) => {
      const run: ActiveRun = {
        summary_run_id: data.summary_run_id,
        workflow_id: data.workflow_id,
        session_number: sessionNumber,
        term_number: termNumber,
        mode,
      };
      saveActiveRun(run);
      setActiveRun(run);
    },
  });

  const status = statusQuery.data?.status;
  const isDone = status != null && TERMINAL_STATUSES.includes(status);

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <h2 className="text-xl font-semibold">Summarize Session</h2>
      <p className="text-sm text-gray-500">
        Start a summarization workflow that exports session data, chunks it, and
        runs Claude Agent SDK to produce hierarchical summaries.
      </p>

      <div className="flex flex-wrap gap-4">
        <label className="flex flex-col gap-1 text-sm font-medium">
          Session Number
          <input
            type="number"
            min={1}
            value={sessionNumber}
            onChange={(e) => setSessionNumber(Number(e.target.value))}
            disabled={isRunning && !isDone}
            className="w-32 rounded border border-gray-300 px-3 py-2 text-sm disabled:opacity-50"
          />
        </label>
        <label className="flex flex-col gap-1 text-sm font-medium">
          Term Number
          <input
            type="number"
            min={1}
            value={termNumber}
            onChange={(e) => setTermNumber(Number(e.target.value))}
            disabled={isRunning && !isDone}
            className="w-32 rounded border border-gray-300 px-3 py-2 text-sm disabled:opacity-50"
          />
        </label>
        <fieldset
          className="flex flex-col gap-1 text-sm font-medium"
          disabled={isRunning && !isDone}
        >
          <legend className="text-sm font-medium">Mode</legend>
          <div className="flex gap-4 pt-1">
            <label className="flex items-center gap-1.5">
              <input
                type="radio"
                name="mode"
                value="full"
                checked={mode === "full"}
                onChange={() => setMode("full")}
              />
              Full Session
            </label>
            <label className="flex items-center gap-1.5">
              <input
                type="radio"
                name="mode"
                value="test"
                checked={mode === "test"}
                onChange={() => setMode("test")}
              />
              Integration Test
            </label>
          </div>
        </fieldset>
      </div>

      <button
        onClick={() => mutation.mutate()}
        disabled={mutation.isPending || (isRunning && !isDone)}
        className="rounded bg-accent px-4 py-2 text-sm font-medium text-white hover:opacity-90 disabled:opacity-50"
      >
        {mutation.isPending ? "Starting\u2026" : "Start Summarization"}
      </button>

      {mutation.isError && (
        <div className="rounded border border-red-300 bg-red-50 p-3 text-sm text-red-700">
          {mutation.error.message}
        </div>
      )}

      {activeRun && (
        <RunCard
          run={activeRun}
          status={statusQuery.data}
          isLoading={statusQuery.isLoading}
          isDone={isDone}
          onDismiss={handleDismiss}
        />
      )}
    </div>
  );
}

function RunCard({
  run,
  status,
  isLoading,
  isDone,
  onDismiss,
}: {
  run: ActiveRun;
  status?: SummaryRunStatus;
  isLoading: boolean;
  isDone: boolean;
  onDismiss: () => void;
}) {
  const borderColor = isDone
    ? status?.status === "completed"
      ? "border-green-300 bg-green-50"
      : "border-red-300 bg-red-50"
    : "border-blue-300 bg-blue-50";

  return (
    <div className={`space-y-4 rounded border p-4 text-sm ${borderColor}`}>
      <div className="flex items-center justify-between">
        <p className="font-medium">
          Session {run.session_number} &middot; Term {run.term_number} &middot;{" "}
          <span className="rounded bg-gray-200 px-1.5 py-0.5 text-xs font-semibold uppercase">
            {run.mode}
          </span>
        </p>
        {isDone && (
          <button
            onClick={onDismiss}
            className="text-xs text-gray-500 underline hover:text-gray-700"
          >
            Dismiss
          </button>
        )}
      </div>

      {/* Stage progress */}
      <StageProgress
        currentStage={status?.current_stage}
        isDone={isDone}
        isFailed={status?.status === "failed"}
        isTest={run.mode === "test"}
      />

      {/* Chunk progress */}
      {status?.current_stage === "summarize_chunks" &&
        status.total_chunks != null &&
        status.total_chunks > 0 && (
          <ChunkProgress
            completed={status.completed_chunks}
            total={status.total_chunks}
          />
        )}

      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-gray-700">
        <dt className="font-medium">Run ID</dt>
        <dd className="font-mono text-xs">{run.summary_run_id}</dd>
        <dt className="font-medium">Workflow ID</dt>
        <dd className="font-mono text-xs">{run.workflow_id}</dd>
        <dt className="font-medium">Status</dt>
        <dd className="flex items-center gap-2">
          {isLoading ? (
            "Loading\u2026"
          ) : (
            <>
              <StatusBadge status={status?.status ?? "unknown"} />
              {!isDone && (
                <span className="animate-pulse text-xs text-blue-600">
                  polling\u2026
                </span>
              )}
            </>
          )}
        </dd>
        {status?.current_stage && (
          <>
            <dt className="font-medium">Stage</dt>
            <dd>{status.current_stage.replace(/_/g, " ")}</dd>
          </>
        )}
        {status?.started_at && (
          <>
            <dt className="font-medium">Started</dt>
            <dd>{new Date(status.started_at).toLocaleString()}</dd>
          </>
        )}
        {status?.finished_at && (
          <>
            <dt className="font-medium">Finished</dt>
            <dd>{new Date(status.finished_at).toLocaleString()}</dd>
          </>
        )}
        {status?.error && (
          <>
            <dt className="font-medium text-red-700">Error</dt>
            <dd className="text-red-700">{status.error}</dd>
          </>
        )}
      </dl>

      <a
        href={`${TEMPORAL_UI_BASE}/namespaces/default/workflows/${encodeURIComponent(run.workflow_id)}`}
        target="_blank"
        rel="noopener noreferrer"
        className="inline-block rounded bg-accent px-3 py-1.5 text-xs font-medium text-white hover:opacity-90"
      >
        Open in Temporal UI &rarr;
      </a>
    </div>
  );
}

function StageProgress({
  currentStage,
  isDone,
  isFailed,
  isTest,
}: {
  currentStage?: string;
  isDone: boolean;
  isFailed: boolean;
  isTest: boolean;
}) {
  const stages = isTest
    ? STAGES.filter(
        (s) => s.key === "prepare_workspace" || s.key === "summarize_chunks",
      )
    : STAGES;

  const currentIdx = currentStage
    ? stages.findIndex((s) => s.key === currentStage)
    : -1;

  return (
    <div className="flex items-center gap-1">
      {stages.map((stage, idx) => {
        let state: "done" | "active" | "pending" | "failed" = "pending";
        if (isDone && !isFailed) {
          state = "done";
        } else if (isFailed && idx === currentIdx) {
          state = "failed";
        } else if (isFailed && idx < currentIdx) {
          state = "done";
        } else if (idx < currentIdx) {
          state = "done";
        } else if (idx === currentIdx) {
          state = "active";
        }

        const colors = {
          done: "bg-green-500 text-white",
          active: "bg-blue-500 text-white animate-pulse",
          pending: "bg-gray-200 text-gray-500",
          failed: "bg-red-500 text-white",
        };

        return (
          <div key={stage.key} className="flex items-center gap-1">
            {idx > 0 && (
              <div
                className={`h-0.5 w-4 ${idx <= currentIdx || (isDone && !isFailed) ? "bg-green-400" : "bg-gray-200"}`}
              />
            )}
            <div
              className={`rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap ${colors[state]}`}
              title={stage.label}
            >
              {stage.label}
            </div>
          </div>
        );
      })}
    </div>
  );
}

function ChunkProgress({
  completed,
  total,
}: {
  completed: number;
  total: number;
}) {
  const pct = total > 0 ? Math.round((completed / total) * 100) : 0;

  return (
    <div className="space-y-1">
      <div className="flex justify-between text-xs text-gray-600">
        <span>
          Chunks: {completed}/{total}
        </span>
        <span>{pct}%</span>
      </div>
      <div className="h-2 overflow-hidden rounded-full bg-gray-200">
        <div
          className="h-full rounded-full bg-blue-500 transition-all duration-300"
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

function StatusBadge({ status }: { status: string }) {
  const colors: Record<string, string> = {
    queued: "bg-yellow-100 text-yellow-800",
    running: "bg-blue-100 text-blue-800",
    completed: "bg-green-100 text-green-800",
    failed: "bg-red-100 text-red-800",
  };
  return (
    <span
      className={`rounded-full px-2 py-0.5 text-xs font-medium ${colors[status] ?? "bg-gray-100 text-gray-800"}`}
    >
      {status}
    </span>
  );
}
