import { useState, useCallback, useEffect } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";

const TEMPORAL_UI_BASE = "http://localhost:8233";
const STORAGE_KEY = "admin_enrich_active_run";

interface EnrichResponse {
  summary_run_id: string;
  status: string;
  workflow_id: string;
}

interface RunStatus {
  summary_run_id: string;
  target_term: number;
  target_session_number: number;
  mode: string;
  status: string;
  current_stage?: string;
  error?: string;
  started_at?: string;
  finished_at?: string;
}

interface ActiveRun {
  summary_run_id: string;
  workflow_id: string;
  summary_id: number;
}

const STAGES = [
  { key: "fetch_summary", label: "Fetch Summary" },
  { key: "web_enrich", label: "Web Enrichment" },
  { key: "nkod_enrich", label: "NKOD Enrichment" },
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

async function startEnrich(
  summaryId: number,
  webEnrichmentEnabled: boolean,
  nkodEnrichmentEnabled: boolean,
): Promise<EnrichResponse> {
  const res = await fetch(`/v1/enrich/summaries/${summaryId}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      web_enrichment_enabled: webEnrichmentEnabled,
      nkod_enrichment_enabled: nkodEnrichmentEnabled,
    }),
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || `HTTP ${res.status}`);
  }
  return res.json();
}

async function fetchRunStatus(runId: string): Promise<RunStatus> {
  const res = await fetch(`/v1/summarize/runs/${runId}`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

const TERMINAL_STATUSES = ["completed", "failed"];

export function AdminEnrichPage() {
  const [summaryId, setSummaryId] = useState(1);
  const [webEnrichmentEnabled, setWebEnrichmentEnabled] = useState(true);
  const [nkodEnrichmentEnabled, setNkodEnrichmentEnabled] = useState(true);
  const [activeRun, setActiveRun] = useState<ActiveRun | null>(loadActiveRun);

  const isRunning = activeRun != null;
  const runId = activeRun?.summary_run_id;

  const statusQuery = useQuery({
    queryKey: ["enrich-run", runId],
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
      statusQuery.error instanceof Error &&
      statusQuery.error.message.includes("HTTP 404")
    ) {
      handleDismiss();
    }
  }, [activeRun, handleDismiss, statusQuery.error, statusQuery.isError]);

  const mutation = useMutation({
    mutationFn: () =>
      startEnrich(summaryId, webEnrichmentEnabled, nkodEnrichmentEnabled),
    onSuccess: (data) => {
      const run: ActiveRun = {
        summary_run_id: data.summary_run_id,
        workflow_id: data.workflow_id,
        summary_id: summaryId,
      };
      saveActiveRun(run);
      setActiveRun(run);
    },
  });

  const status = statusQuery.data?.status;
  const isDone = status != null && TERMINAL_STATUSES.includes(status);

  return (
    <div className="mx-auto max-w-2xl space-y-6">
      <h2 className="text-xl font-semibold">Enrich Summary</h2>
      <p className="text-sm text-gray-500">
        Reuse an existing stored summary and run enrichment on top of it. This
        is useful when the initial summarization is expensive and you only want
        to retry web or NKOD enrichment.
      </p>

      <div className="flex flex-wrap items-end gap-4">
        <label className="flex flex-col gap-1 text-sm font-medium">
          Summary ID
          <input
            type="number"
            min={1}
            value={summaryId}
            onChange={(e) => setSummaryId(Number(e.target.value))}
            disabled={isRunning && !isDone}
            className="w-40 rounded border border-gray-300 px-3 py-2 text-sm disabled:opacity-50"
          />
        </label>

        <label className="flex items-center gap-2 pb-2 text-sm font-medium">
          <input
            type="checkbox"
            checked={webEnrichmentEnabled}
            onChange={(e) => setWebEnrichmentEnabled(e.target.checked)}
            disabled={isRunning && !isDone}
          />
          Use web enrichment
        </label>

        <label className="flex items-center gap-2 pb-2 text-sm font-medium">
          <input
            type="checkbox"
            checked={nkodEnrichmentEnabled}
            onChange={(e) => setNkodEnrichmentEnabled(e.target.checked)}
            disabled={isRunning && !isDone}
          />
          Use NKOD enrichment
        </label>

        <button
          type="button"
          onClick={() => mutation.mutate()}
          disabled={
            mutation.isPending ||
            (isRunning && !isDone) ||
            (!webEnrichmentEnabled && !nkodEnrichmentEnabled)
          }
          className="rounded bg-accent px-4 py-2 text-sm font-medium text-white hover:opacity-90 disabled:opacity-50"
        >
          {mutation.isPending ? "Starting\u2026" : "Start Enrichment"}
        </button>
      </div>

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
  status?: RunStatus;
  isLoading: boolean;
  isDone: boolean;
  onDismiss: () => void;
}) {
  const borderColor = isDone
    ? status?.status === "completed"
      ? "border-green-300 bg-green-50"
      : "border-red-300 bg-red-50"
    : "border-blue-300 bg-blue-50";

  const currentStage = status?.current_stage;
  const currentIdx = currentStage
    ? STAGES.findIndex((s) => s.key === currentStage)
    : -1;

  return (
    <div className={`space-y-4 rounded border p-4 text-sm ${borderColor}`}>
      <div className="flex items-center justify-between">
        <p className="font-medium">
          Summary #{run.summary_id} &middot;{" "}
          <span className="rounded bg-gray-200 px-1.5 py-0.5 text-xs font-semibold uppercase">
            enrich
          </span>
        </p>
        {isDone && (
          <button
            type="button"
            onClick={onDismiss}
            className="text-xs text-gray-500 underline hover:text-gray-700"
          >
            Dismiss
          </button>
        )}
      </div>

      {/* Stage progress */}
      <div className="flex items-center gap-1">
        {STAGES.map((stage, idx) => {
          let state: "done" | "active" | "pending" | "failed" = "pending";
          if (isDone && status?.status === "completed") {
            state = "done";
          } else if (
            isDone &&
            status?.status === "failed" &&
            idx === currentIdx
          ) {
            state = "failed";
          } else if (
            isDone &&
            status?.status === "failed" &&
            idx < currentIdx
          ) {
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
                  className={`h-0.5 w-4 ${idx <= currentIdx || (isDone && status?.status === "completed") ? "bg-green-400" : "bg-gray-200"}`}
                />
              )}
              <div
                className={`rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap ${colors[state]}`}
              >
                {stage.label}
              </div>
            </div>
          );
        })}
      </div>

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
                  polling&hellip;
                </span>
              )}
            </>
          )}
        </dd>
        {currentStage && (
          <>
            <dt className="font-medium">Stage</dt>
            <dd>{currentStage.replace(/_/g, " ")}</dd>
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
