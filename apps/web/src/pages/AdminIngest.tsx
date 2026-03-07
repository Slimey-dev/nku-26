import { useState, useEffect, useCallback } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";

const TEMPORAL_UI_BASE = "http://localhost:8233";
const STORAGE_KEY = "admin_ingest_active_run";

interface IngestResponse {
  ingest_run_id: string;
  status: string;
  workflow_id: string;
}

interface IngestRunStatus {
  ingest_run_id: string;
  target_term: number;
  target_session_number: number;
  status: string;
  source_root_url: string;
  parser_version: string;
  pages_total: number;
  pages_failed: number;
  error?: string;
  started_at?: string;
  finished_at?: string;
}

interface ActiveRun {
  ingest_run_id: string;
  workflow_id: string;
  session_number: number;
  term_number: number;
}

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

async function startIngest(
  sessionNumber: number,
  termNumber: number,
  obdobi: number,
  skipVotes: boolean,
): Promise<IngestResponse> {
  const res = await fetch(`/v1/ingest/sessions/${sessionNumber}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      term_number: termNumber,
      mode: "full",
      obdobi,
      skip_votes: skipVotes,
    }),
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || `HTTP ${res.status}`);
  }
  return res.json();
}

async function fetchRunStatus(runId: string): Promise<IngestRunStatus> {
  const res = await fetch(`/v1/ingest/runs/${runId}`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

const TERMINAL_STATUSES = ["completed", "failed", "terminated"];

function isNotFoundError(error: unknown) {
  return error instanceof Error && error.message.includes("HTTP 404");
}

export function AdminIngestPage() {
  const [sessionNumber, setSessionNumber] = useState(4);
  const [termNumber, setTermNumber] = useState(10);
  const [obdobi, setObdobi] = useState(2025);
  const [skipVotes, setSkipVotes] = useState(true);
  const [activeRun, setActiveRun] = useState<ActiveRun | null>(loadActiveRun);

  const isRunning = activeRun != null;
  const runId = activeRun?.ingest_run_id;

  const statusQuery = useQuery({
    queryKey: ["ingest-run", runId],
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
    mutationFn: () => startIngest(sessionNumber, termNumber, obdobi, skipVotes),
    onSuccess: (data) => {
      const run: ActiveRun = {
        ingest_run_id: data.ingest_run_id,
        workflow_id: data.workflow_id,
        session_number: sessionNumber,
        term_number: termNumber,
      };
      saveActiveRun(run);
      setActiveRun(run);
    },
  });

  const status = statusQuery.data?.status;
  const isDone = status != null && TERMINAL_STATUSES.includes(status);

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <h2 className="text-xl font-semibold">Ingest Session</h2>
      <p className="text-sm text-gray-500">
        Start an ingestion workflow to fetch parliamentary speech data from
        Hlídač státu API.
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
        <label className="flex flex-col gap-1 text-sm font-medium">
          Období (term year)
          <input
            type="number"
            min={2000}
            value={obdobi}
            onChange={(e) => setObdobi(Number(e.target.value))}
            disabled={isRunning && !isDone}
            className="w-32 rounded border border-gray-300 px-3 py-2 text-sm disabled:opacity-50"
          />
        </label>
      </div>

      <div className="flex items-center gap-4">
        <label className="flex items-center gap-2 text-sm font-medium">
          <input
            type="checkbox"
            checked={skipVotes}
            onChange={(e) => setSkipVotes(e.target.checked)}
            disabled={isRunning && !isDone}
            className="rounded border-gray-300"
          />
          Skip votes
        </label>
      </div>

      <button
        onClick={() => mutation.mutate()}
        disabled={mutation.isPending || (isRunning && !isDone)}
        className="rounded bg-accent px-4 py-2 text-sm font-medium text-white hover:opacity-90 disabled:opacity-50"
      >
        {mutation.isPending ? "Starting…" : "Start Ingestion"}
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
  status?: IngestRunStatus;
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
    <div className={`space-y-3 rounded border p-4 text-sm ${borderColor}`}>
      <div className="flex items-center justify-between">
        <p className="font-medium">
          Session {run.session_number} &middot; Term {run.term_number}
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

      <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-gray-700">
        <dt className="font-medium">Run ID</dt>
        <dd className="font-mono text-xs">{run.ingest_run_id}</dd>
        <dt className="font-medium">Workflow ID</dt>
        <dd className="font-mono text-xs">{run.workflow_id}</dd>
        <dt className="font-medium">Status</dt>
        <dd className="flex items-center gap-2">
          {isLoading ? (
            "Loading…"
          ) : (
            <>
              <StatusBadge status={status?.status ?? "unknown"} />
              {!isDone && (
                <span className="animate-pulse text-xs text-blue-600">
                  polling…
                </span>
              )}
            </>
          )}
        </dd>
        {status && status.pages_total > 0 && (
          <>
            <dt className="font-medium">Pages</dt>
            <dd>
              {status.pages_total} total
              {status.pages_failed > 0 && `, ${status.pages_failed} failed`}
            </dd>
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

function StatusBadge({ status }: { status: string }) {
  const colors: Record<string, string> = {
    queued: "bg-yellow-100 text-yellow-800",
    running: "bg-blue-100 text-blue-800",
    completed: "bg-green-100 text-green-800",
    failed: "bg-red-100 text-red-800",
    terminated: "bg-orange-100 text-orange-800",
  };
  return (
    <span
      className={`rounded-full px-2 py-0.5 text-xs font-medium ${colors[status] ?? "bg-gray-100 text-gray-800"}`}
    >
      {status}
    </span>
  );
}
