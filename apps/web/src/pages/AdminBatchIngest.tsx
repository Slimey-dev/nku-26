import { useState, useCallback, useEffect } from "react";
import { useMutation, useQuery, useQueries } from "@tanstack/react-query";

const TEMPORAL_UI_BASE = "http://localhost:8233";
const STORAGE_KEY = "admin_batch_ingest_runs";

interface BatchIngestResponse {
  runs: BatchRunItem[];
}

interface BatchRunItem {
  session_number: number;
  ingest_run_id: string;
  workflow_id: string;
  status: string;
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

const TERMINAL_STATUSES = ["completed", "failed", "terminated"];

function isNotFoundError(error: unknown) {
  return error instanceof Error && error.message.includes("HTTP 404");
}

function loadSavedRuns(): BatchRunItem[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? JSON.parse(raw) : [];
  } catch {
    return [];
  }
}

function saveRuns(runs: BatchRunItem[]) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(runs));
}

function clearRuns() {
  localStorage.removeItem(STORAGE_KEY);
}

async function startBatchIngest(
  termNumber: number,
  obdobi: number,
  skipVotes: boolean,
): Promise<BatchIngestResponse> {
  const res = await fetch("/v1/ingest/all", {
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

export function AdminBatchIngestPage() {
  const [termNumber, setTermNumber] = useState(10);
  const [obdobi, setObdobi] = useState(2025);
  const [skipVotes, setSkipVotes] = useState(true);
  const [runs, setRuns] = useState<BatchRunItem[]>(loadSavedRuns);

  const hasRuns = runs.length > 0;

  const mutation = useMutation({
    mutationFn: () => startBatchIngest(termNumber, obdobi, skipVotes),
    onSuccess: (data) => {
      setRuns(data.runs);
      saveRuns(data.runs);
    },
  });

  const handleDismiss = useCallback(() => {
    clearRuns();
    setRuns([]);
  }, []);

  // Poll status for all active runs
  const trackedRuns = runs.filter(
    (r) => r.ingest_run_id && !r.status.startsWith("error"),
  );

  const statusQueries = useQueries({
    queries: runs
      .filter((r) => r.ingest_run_id && !r.status.startsWith("error"))
      .map((r) => ({
        queryKey: ["ingest-run", r.ingest_run_id],
        queryFn: () => fetchRunStatus(r.ingest_run_id),
        refetchInterval: (query: any) => {
          const status = query.state.data?.status;
          if (status && TERMINAL_STATUSES.includes(status)) return false;
          return 5000;
        },
      })),
  });

  useEffect(() => {
    const staleRunIds = trackedRuns
      .filter((_, index) => {
        const query = statusQueries[index];
        return query?.isError && isNotFoundError(query.error);
      })
      .map((run) => run.ingest_run_id);

    if (staleRunIds.length === 0) {
      return;
    }

    setRuns((previousRuns) => {
      const nextRuns = previousRuns.filter(
        (run) => !staleRunIds.includes(run.ingest_run_id),
      );
      if (nextRuns.length === 0) {
        clearRuns();
      } else {
        saveRuns(nextRuns);
      }
      return nextRuns;
    });
  }, [statusQueries, trackedRuns]);

  const statusMap = new Map<string, IngestRunStatus>();
  statusQueries.forEach((q) => {
    if (q.data) statusMap.set(q.data.ingest_run_id, q.data);
  });

  const allDone =
    hasRuns &&
    runs.every((r) => {
      if (r.status.startsWith("error")) return true;
      const s = statusMap.get(r.ingest_run_id);
      return s != null && TERMINAL_STATUSES.includes(s.status);
    });

  const summary = hasRuns
    ? {
        total: runs.length,
        queued: runs.filter((r) => {
          const s = statusMap.get(r.ingest_run_id);
          return !s || s.status === "queued";
        }).length,
        running: runs.filter(
          (r) => statusMap.get(r.ingest_run_id)?.status === "running",
        ).length,
        completed: runs.filter(
          (r) => statusMap.get(r.ingest_run_id)?.status === "completed",
        ).length,
        failed: runs.filter(
          (r) =>
            r.status.startsWith("error") ||
            ["failed", "terminated"].includes(
              statusMap.get(r.ingest_run_id)?.status ?? "",
            ),
        ).length,
      }
    : null;

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <h2 className="text-xl font-semibold">Batch Ingest — All Sessions</h2>
      <p className="text-sm text-gray-500">
        Discover all sessions from Hlídač státu API and start an ingestion
        workflow for each one.
      </p>

      <div className="flex items-end gap-4">
        <label className="flex flex-col gap-1 text-sm font-medium">
          Term Number
          <input
            type="number"
            min={1}
            value={termNumber}
            onChange={(e) => setTermNumber(Number(e.target.value))}
            disabled={hasRuns && !allDone}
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
            disabled={hasRuns && !allDone}
            className="w-32 rounded border border-gray-300 px-3 py-2 text-sm disabled:opacity-50"
          />
        </label>
        <label className="flex items-center gap-2 text-sm font-medium">
          <input
            type="checkbox"
            checked={skipVotes}
            onChange={(e) => setSkipVotes(e.target.checked)}
            disabled={hasRuns && !allDone}
            className="rounded border-gray-300"
          />
          Skip votes
        </label>
        <button
          onClick={() => mutation.mutate()}
          disabled={mutation.isPending || (hasRuns && !allDone)}
          className="rounded bg-accent px-4 py-2 text-sm font-medium text-white hover:opacity-90 disabled:opacity-50"
        >
          {mutation.isPending ? "Discovering sessions…" : "Ingest All Sessions"}
        </button>
        {allDone && (
          <button
            onClick={handleDismiss}
            className="rounded border border-gray-300 px-3 py-2 text-sm text-gray-600 hover:bg-gray-50"
          >
            Clear
          </button>
        )}
      </div>

      {mutation.isError && (
        <div className="rounded border border-red-300 bg-red-50 p-3 text-sm text-red-700">
          {mutation.error.message}
        </div>
      )}

      {summary && (
        <div className="flex gap-3 text-sm">
          <span className="font-medium">{summary.total} sessions</span>
          <span className="text-yellow-700">{summary.queued} queued</span>
          <span className="text-blue-700">{summary.running} running</span>
          <span className="text-green-700">{summary.completed} completed</span>
          {summary.failed > 0 && (
            <span className="text-red-700">{summary.failed} failed</span>
          )}
          {!allDone && (
            <span className="animate-pulse text-blue-600">polling…</span>
          )}
        </div>
      )}

      {hasRuns && (
        <div className="space-y-2">
          {runs.map((run) => {
            const status = statusMap.get(run.ingest_run_id);
            const displayStatus = run.status.startsWith("error")
              ? run.status
              : (status?.status ?? "queued");
            return (
              <RunRow
                key={run.ingest_run_id}
                run={run}
                displayStatus={displayStatus}
                status={status}
              />
            );
          })}
        </div>
      )}
    </div>
  );
}

function RunRow({
  run,
  displayStatus,
  status,
}: {
  run: BatchRunItem;
  displayStatus: string;
  status?: IngestRunStatus;
}) {
  const isError =
    displayStatus.startsWith("error") ||
    ["failed", "terminated"].includes(displayStatus);
  const isDone =
    TERMINAL_STATUSES.includes(displayStatus) ||
    displayStatus.startsWith("error");

  return (
    <div
      className={`flex items-center justify-between rounded border px-4 py-2 text-sm ${
        isError
          ? "border-red-200 bg-red-50"
          : displayStatus === "completed"
            ? "border-green-200 bg-green-50"
            : displayStatus === "running"
              ? "border-blue-200 bg-blue-50"
              : "border-gray-200 bg-gray-50"
      }`}
    >
      <div className="flex items-center gap-3">
        <span className="font-medium">Session {run.session_number}</span>
        <StatusBadge status={displayStatus} />
        {status && status.pages_total > 0 && (
          <span className="text-xs text-gray-500">
            {status.pages_total} pages
            {status.pages_failed > 0 && `, ${status.pages_failed} failed`}
          </span>
        )}
        {status?.error && (
          <span className="text-xs text-red-600">{status.error}</span>
        )}
      </div>
      <div className="flex items-center gap-2">
        <span className="font-mono text-xs text-gray-400">
          {run.ingest_run_id}
        </span>
        {run.workflow_id && (
          <a
            href={`${TEMPORAL_UI_BASE}/namespaces/default/workflows/${encodeURIComponent(run.workflow_id)}`}
            target="_blank"
            rel="noopener noreferrer"
            className="text-xs text-accent underline hover:opacity-80"
          >
            Temporal
          </a>
        )}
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
    terminated: "bg-orange-100 text-orange-800",
  };
  const c = status.startsWith("error")
    ? "bg-red-100 text-red-800"
    : (colors[status] ?? "bg-gray-100 text-gray-800");
  return (
    <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${c}`}>
      {status}
    </span>
  );
}
