import { useMutation, useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useState } from "react";

const STORAGE_KEY = "member_scrape_active_run";
const TEMPORAL_UI_BASE = "http://localhost:8233";
const TERMINAL_STATUSES = ["completed", "failed", "terminated"];

type MemberScrapeStartResponse = {
  run_id: string;
  status: string;
  workflow_id: string;
  term_number: number;
  source_root_url: string;
  parser_version: string;
};

type IngestRunStatus = {
  ingest_run_id: string;
  target_term: number;
  target_session_number: number;
  status: string;
  source_root_url: string;
  parser_version: string;
  pages_total: number;
  pages_failed: number;
  members_count?: number;
  affiliations_count?: number;
  seats_count?: number;
  error?: string;
  started_at?: string;
  finished_at?: string;
};

type ActiveRun = {
  run_id: string;
  workflow_id: string;
  term_number: number;
  source_root_url: string;
  parser_version: string;
};

function loadActiveRun(): ActiveRun | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? (JSON.parse(raw) as ActiveRun) : null;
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

function isNotFoundError(error: unknown) {
  return error instanceof Error && error.message.includes("HTTP 404");
}

async function triggerMemberScrape(termNumber: number, sourceRootUrl: string) {
  const res = await fetch("/v1/members/scrape", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      term_number: termNumber,
      source_root_url: sourceRootUrl.trim() || undefined,
    }),
  });
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || `HTTP ${res.status}`);
  }
  return (await res.json()) as MemberScrapeStartResponse;
}

async function fetchRunStatus(runId: string) {
  const res = await fetch(`/v1/ingest/runs/${runId}`);
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || `HTTP ${res.status}`);
  }
  return (await res.json()) as IngestRunStatus;
}

export function MemberScrapePage() {
  const [termNumber, setTermNumber] = useState(10);
  const [sourceRootUrl, setSourceRootUrl] = useState(
    "https://www.psp.cz/eknih/2025ps/stenprot",
  );
  const [activeRun, setActiveRun] = useState<ActiveRun | null>(loadActiveRun);

  const runId = activeRun?.run_id;

  const statusQuery = useQuery({
    queryKey: ["member-scrape-run", runId],
    queryFn: () => fetchRunStatus(runId!),
    enabled: !!runId,
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      if (status && TERMINAL_STATUSES.includes(status)) return false;
      return 3000;
    },
  });

  const dismissRun = useCallback(() => {
    clearActiveRun();
    setActiveRun(null);
  }, []);

  useEffect(() => {
    if (
      activeRun &&
      statusQuery.isError &&
      isNotFoundError(statusQuery.error)
    ) {
      dismissRun();
    }
  }, [activeRun, dismissRun, statusQuery.error, statusQuery.isError]);

  const mutation = useMutation({
    mutationFn: () => triggerMemberScrape(termNumber, sourceRootUrl),
    onSuccess: (data) => {
      const run: ActiveRun = {
        run_id: data.run_id,
        workflow_id: data.workflow_id,
        term_number: data.term_number,
        source_root_url: data.source_root_url,
        parser_version: data.parser_version,
      };
      saveActiveRun(run);
      setActiveRun(run);
    },
  });

  const isDone = statusQuery.data?.status
    ? TERMINAL_STATUSES.includes(statusQuery.data.status)
    : false;
  const showPersistedCounts =
    statusQuery.data?.members_count != null ||
    statusQuery.data?.affiliations_count != null ||
    statusQuery.data?.seats_count != null;

  return (
    <div className="mx-auto max-w-3xl space-y-6">
      <div>
        <h2 className="text-xl font-semibold">Manual Member Scrape</h2>
        <p className="text-sm text-gray-500">
          Queue the PSP roster/profile scrape through Temporal so member refresh
          behaves like the rest of the scraping pipeline.
        </p>
      </div>

      <div className="rounded-[24px] border border-slate-200 bg-[linear-gradient(135deg,#f8fafc_0%,#eef2ff_100%)] p-6 shadow-sm">
        <div className="grid gap-4 md:grid-cols-2">
          <label className="flex flex-col gap-1 text-sm font-medium">
            Term number
            <input
              type="number"
              min={1}
              value={termNumber}
              onChange={(event) => setTermNumber(Number(event.target.value))}
              className="rounded border border-gray-300 px-3 py-2 text-sm"
            />
          </label>
          <label className="flex flex-col gap-1 text-sm font-medium">
            Source root URL
            <input
              type="text"
              value={sourceRootUrl}
              onChange={(event) => setSourceRootUrl(event.target.value)}
              className="rounded border border-gray-300 px-3 py-2 text-sm"
            />
          </label>
        </div>

        <div className="mt-4 flex items-center gap-3">
          <button
            type="button"
            onClick={() => mutation.mutate()}
            disabled={mutation.isPending || (!!activeRun && !isDone)}
            className="rounded bg-accent px-4 py-2 text-sm font-medium text-white hover:opacity-90 disabled:opacity-50"
          >
            {mutation.isPending ? "Queueing…" : "Run Member Scrape"}
          </button>
          <span className="text-xs text-slate-500">
            The request only queues the workflow. Progress and final state come
            from the ingest run status.
          </span>
        </div>
      </div>

      {mutation.isError && (
        <div className="rounded border border-red-200 bg-red-50 p-4 text-sm text-red-700">
          {mutation.error.message}
        </div>
      )}

      {activeRun && (
        <div
          className={`space-y-4 rounded-[24px] border p-6 ${isDone ? (statusQuery.data?.status === "completed" ? "border-emerald-200 bg-emerald-50" : "border-red-200 bg-red-50") : "border-blue-200 bg-blue-50"}`}
        >
          <div className="flex items-start justify-between gap-4">
            <div>
              <h3 className="text-lg font-semibold text-slate-900">
                Member scrape run
              </h3>
              <p className="mt-1 text-sm text-slate-700">
                Run {activeRun.run_id} is {statusQuery.data?.status ?? "queued"}
                .
              </p>
            </div>
            <div className="flex items-center gap-3">
              {isDone && (
                <button
                  type="button"
                  onClick={dismissRun}
                  className="text-xs text-slate-500 underline hover:text-slate-700"
                >
                  Dismiss
                </button>
              )}
              <span
                className={`rounded-full px-3 py-1 text-xs font-semibold uppercase tracking-[0.18em] text-white ${statusQuery.data?.status === "completed" ? "bg-emerald-700" : statusQuery.data?.status === "failed" || statusQuery.data?.status === "terminated" ? "bg-red-700" : "bg-blue-700"}`}
              >
                {statusQuery.isLoading
                  ? "loading"
                  : (statusQuery.data?.status ?? activeRun)
                    ? "queued"
                    : "queued"}
              </span>
            </div>
          </div>

          <div className="grid gap-4 md:grid-cols-3">
            <ResultCard
              label="Pages fetched"
              value={`${statusQuery.data?.pages_total ?? 0}`}
            />
            <ResultCard
              label="Pages failed"
              value={`${statusQuery.data?.pages_failed ?? 0}`}
            />
            <ResultCard
              label="Target term"
              value={`${activeRun.term_number}`}
            />
          </div>

          {showPersistedCounts && (
            <div className="grid gap-4 md:grid-cols-3">
              <ResultCard
                label="Members persisted"
                value={`${statusQuery.data?.members_count ?? 0}`}
              />
              <ResultCard
                label="Affiliations persisted"
                value={`${statusQuery.data?.affiliations_count ?? 0}`}
              />
              <ResultCard
                label="Seats persisted"
                value={`${statusQuery.data?.seats_count ?? 0}`}
              />
            </div>
          )}

          <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-2 text-sm text-slate-900">
            <dt className="font-medium">Workflow</dt>
            <dd className="font-mono text-xs">{activeRun.workflow_id}</dd>
            <dt className="font-medium">Term</dt>
            <dd>{activeRun.term_number}</dd>
            <dt className="font-medium">Source root</dt>
            <dd className="break-all">{activeRun.source_root_url}</dd>
            <dt className="font-medium">Parser version</dt>
            <dd>{activeRun.parser_version}</dd>
            {statusQuery.data?.started_at && (
              <>
                <dt className="font-medium">Started</dt>
                <dd>
                  {new Date(statusQuery.data.started_at).toLocaleString()}
                </dd>
              </>
            )}
            {statusQuery.data?.finished_at && (
              <>
                <dt className="font-medium">Finished</dt>
                <dd>
                  {new Date(statusQuery.data.finished_at).toLocaleString()}
                </dd>
              </>
            )}
            {statusQuery.data?.error && (
              <>
                <dt className="font-medium">Error</dt>
                <dd className="text-red-700">{statusQuery.data.error}</dd>
              </>
            )}
          </dl>

          <a
            href={`${TEMPORAL_UI_BASE}/namespaces/default/workflows/${encodeURIComponent(activeRun.workflow_id)}`}
            target="_blank"
            rel="noreferrer"
            className="inline-block text-sm text-accent underline"
          >
            Open in Temporal UI
          </a>
        </div>
      )}
    </div>
  );
}

function ResultCard({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-2xl border border-emerald-200 bg-white px-4 py-3">
      <div className="text-xs uppercase tracking-[0.18em] text-emerald-700">
        {label}
      </div>
      <div className="mt-2 text-2xl font-semibold text-emerald-950">
        {value}
      </div>
    </div>
  );
}
