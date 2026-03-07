import { useState, useCallback, useEffect, useRef, useMemo } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import Markdown from "react-markdown";
import rehypeRaw from "rehype-raw";
import remarkGfm from "remark-gfm";

const TEMPORAL_UI_BASE = "http://localhost:8233";
const STORAGE_KEY = "admin_summarize_active_run";

const extractTextFromNode = (node: any): string => {
  if (!node) return "";
  if (typeof node === "string") return node;
  if (Array.isArray(node)) return node.map(extractTextFromNode).join("");
  if (node.props && node.props.children)
    return extractTextFromNode(node.props.children);
  return "";
};

interface CreateSummaryResponse {
  summary_run_id: string;
  status: string;
  workflow_id: string;
}

interface SummarySourceItem {
  source_type: string;
  source_id: number;
  source_context?: Record<string, unknown> | null;
}

interface SummaryResult {
  session_number: number;
  type: string;
  language: string;
  version: number;
  content_markdown: string;
  content_json?: Record<string, unknown> | null;
  sources?: SummarySourceItem[] | null;
}

interface TranscriptUtterance {
  id: number;
  utterance_seq: number;
  day_order: number;
  text: string;
  source_speech_url: string;
  started_at?: string | null;
  speaker_label?: string | null;
  speaker_role?: string | null;
  member_name?: string | null;
  member_party?: string | null;
  agenda_title?: string | null;
}

interface TranscriptResponse {
  term_number: number;
  session_number: number;
  utterance_count: number;
  day_count: number;
  utterances: TranscriptUtterance[];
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

async function fetchSummaryResult(
  sessionNumber: number,
): Promise<SummaryResult> {
  const res = await fetch(`/v1/sessions/${sessionNumber}/summary?type=session`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

async function fetchTranscript(
  sessionNumber: number,
): Promise<TranscriptResponse> {
  const res = await fetch(`/v1/sessions/${sessionNumber}/utterances`);
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

async function startSummarize(
  sessionNumber: number,
  termNumber: number,
  mode: string,
  webEnrichmentEnabled: boolean,
): Promise<CreateSummaryResponse> {
  const res = await fetch(`/v1/summarize/sessions/${sessionNumber}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      term_number: termNumber,
      mode,
      web_enrichment_enabled: webEnrichmentEnabled,
    }),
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
  const [webEnrichmentEnabled, setWebEnrichmentEnabled] = useState(true);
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
    mutationFn: () =>
      startSummarize(
        sessionNumber,
        termNumber,
        mode,
        webEnrichmentEnabled,
      ),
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
  const isCompleted = status === "completed";

  const summaryQuery = useQuery({
    queryKey: ["summary-result", activeRun?.session_number],
    queryFn: () => fetchSummaryResult(activeRun!.session_number),
    enabled: isCompleted && activeRun != null,
  });

  return (
    <div className="mx-auto max-w-4xl space-y-6">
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
        <label className="flex items-center gap-2 pt-6 text-sm font-medium">
          <input
            type="checkbox"
            checked={webEnrichmentEnabled}
            onChange={(e) => setWebEnrichmentEnabled(e.target.checked)}
            disabled={isRunning && !isDone}
          />
          Use web enrichment
        </label>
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

      {isCompleted && summaryQuery.data && (
        <SummaryDisplay
          summary={summaryQuery.data}
          sessionNumber={activeRun!.session_number}
        />
      )}
      {isCompleted && summaryQuery.isLoading && (
        <div className="rounded border border-gray-200 p-4 text-sm text-gray-500">
          Loading summary result…
        </div>
      )}
      {isCompleted && summaryQuery.isError && (
        <div className="rounded border border-amber-200 bg-amber-50 p-4 text-sm text-amber-800">
          Could not load summary result. It may not have been persisted yet.
        </div>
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

// ---------------------------------------------------------------------------
// Summary Display with clickable [U{id}] references
// ---------------------------------------------------------------------------

function SummaryDisplay({
  summary,
  sessionNumber,
}: {
  summary: SummaryResult;
  sessionNumber: number;
}) {
  const [modalUtteranceId, setModalUtteranceId] = useState<number | null>(null);

  const utteranceSources = useMemo(() => {
    return (summary.sources ?? []).filter((s) => s.source_type === "utterance");
  }, [summary.sources]);

  const webSources = useMemo(() => {
    return (summary.sources ?? []).filter((s) => s.source_type === "web");
  }, [summary.sources]);

  // Strip the trailing "Zdroje:" / "Sources:" section that the LLM appends
  // to the markdown — we render sources programmatically from the DB instead.
  // Matches formats like: **Zdroje:** / ## Zdroje: / Zdroje: / ---\n**Zdroje:**
  // Then replace [U{id}] and [{N}] with custom HTML tags.
  const processedMarkdown = useMemo(() => {
    const stripped = summary.content_markdown.replace(
      /\n+(?:---\s*\n+)?(?:\*{1,2}|#{1,4}\s*)?(?:Zdroje|Sources|References)\s*:?\s*(?:\*{1,2})?\s*\n[\s\S]*$/i,
      "",
    );
    return (
      stripped
        // [U1234, U5678] → individual <uref> tags
        .replace(/\[U(\d+(?:,\s*U\d+)*)\]/g, (_match, inner: string) =>
          inner
            .split(/,\s*/)
            .map((tok) => {
              const id = tok.replace(/^U/, "");
              return `<uref data-id="${id}"></uref>`;
            })
            .join(" "),
        )
        .replace(/\[(\d+)\](?!\()/g, '<wref data-id="$1"></wref>')
    );
  }, [summary.content_markdown]);

  // Custom component for <uref> elements — renders a clickable reference badge
  const markdownComponents = useMemo(
    () => ({
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      uref: (props: any) => {
        const id = Number(props["data-id"]);
        if (!id) return null;
        return (
          <button
            onClick={() => setModalUtteranceId(id)}
            className="mx-0.5 inline-flex items-center rounded bg-accent/10 px-1.5 py-0.5 text-xs font-semibold text-accent hover:bg-accent/20 transition-colors cursor-pointer"
            title={`View utterance ${id} in transcript`}
          >
            U{id}
          </button>
        );
      },
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      wref: (props: any) => {
        const id = Number(props["data-id"]);
        if (!id) return null;
        return (
          <button
            onClick={() => {
              const el = document.getElementById(`web-source-${id}`);
              el?.scrollIntoView({ behavior: "smooth", block: "center" });
              el?.classList.add("bg-accent/10");
              setTimeout(() => el?.classList.remove("bg-accent/10"), 2000);
            }}
            className="mx-0.5 inline-flex items-center justify-center rounded-full bg-accent/10 w-5 h-5 text-[10px] font-bold text-accent hover:bg-accent/20 transition-colors cursor-pointer align-super"
            title={`Jump to reference ${id}`}
          >
            {id}
          </button>
        );
      },
      h1: ({ children }: any) => (
        <h1 className="text-2xl font-bold text-gray-900 mt-8 mb-3">
          {children}
        </h1>
      ),
      h2: ({ children }: any) => (
        <h2 className="text-xl font-semibold text-gray-900 mt-6 mb-2 pb-2 border-b border-gray-100">
          {children}
        </h2>
      ),
      h3: ({ children }: any) => (
        <h3 className="text-base font-semibold text-gray-800 mt-5 mb-1.5">
          {children}
        </h3>
      ),
      h4: ({ children }: any) => (
        <h4 className="text-sm font-semibold text-gray-700 mt-4 mb-1">
          {children}
        </h4>
      ),
      p: ({ children }: any) => (
        <p className="text-sm leading-relaxed text-gray-700 mb-3">{children}</p>
      ),
      strong: ({ children }: any) => (
        <strong className="font-semibold text-gray-900">{children}</strong>
      ),
      ul: ({ children }: any) => (
        <ul className="space-y-1 mb-3 ml-4">{children}</ul>
      ),
      ol: ({ children }: any) => (
        <ol className="space-y-1 mb-3 ml-4 list-decimal">{children}</ol>
      ),
      li: ({ children }: any) => (
        <li className="text-sm text-gray-700 leading-relaxed pl-1">
          {children}
        </li>
      ),
      a: ({ href, children }: any) => (
        <a
          href={href}
          target="_blank"
          rel="noreferrer"
          className="text-accent hover:underline"
        >
          {children}
        </a>
      ),
      blockquote: ({ children }: any) => (
        <blockquote className="border-l-3 border-gray-200 pl-4 my-3 text-sm text-gray-600 italic">
          {children}
        </blockquote>
      ),
      hr: () => <hr className="my-6 border-gray-200" />,
      details: ({ children }: any) => {
        const textContent = extractTextFromNode(children).toLowerCase();
        const isWebContext = textContent.includes("kontext z webu");
        return (
          <details
            className={`!p-0 my-4 mx-3 md:mx-6 overflow-hidden rounded-xl border transition-all duration-200 group ${isWebContext ? "border-sky-200 bg-sky-50/20" : "border-gray-200 bg-white shadow-sm"}`}
          >
            {children}
          </details>
        );
      },
      summary: ({ children }: any) => {
        const textContent = extractTextFromNode(children).toLowerCase();
        const isWebContext = textContent.includes("kontext z webu");
        return (
          <summary
            className={`group/summary relative cursor-pointer select-none px-5 py-3 text-sm font-medium transition-colors flex items-center gap-2.5 focus:outline-none text-left ${isWebContext ? "text-sky-800 hover:bg-sky-400/10" : "text-gray-700 hover:bg-black/5"}`}
          >
            <div
              className={`absolute inset-y-0 left-0 w-1 opacity-0 group-hover/summary:opacity-100 transition-opacity ${isWebContext ? "bg-sky-400" : "bg-gray-400"}`}
            />
            {isWebContext ? (
              <svg
                xmlns="http://www.w3.org/2000/svg"
                width="16"
                height="16"
                fill="none"
                viewBox="0 0 24 24"
                strokeWidth="2"
                stroke="currentColor"
                className="text-sky-500 shrink-0"
              >
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  d="M12 21a9.004 9.004 0 008.716-6.747M12 21a9.004 9.004 0 01-8.716-6.747M12 21c2.485 0 4.5-4.03 4.5-9S14.485 3 12 3m0 18c-2.485 0-4.5-4.03-4.5-9S9.515 3 12 3m0 0a8.997 8.997 0 017.843 4.582M12 3a8.997 8.997 0 00-7.843 4.582m15.686 0A11.953 11.953 0 0112 10.5c-2.998 0-5.74-.967-7.843-2.618m15.686 0A8.959 8.959 0 0121 12c0 .778-.099 1.533-.284 2.253m0 0A11.954 11.954 0 0112 15.5c-2.998 0-5.74-.967-7.843-2.618m15.686 0A8.959 8.959 0 003 12c0-.778.099-1.533.284-2.253"
                />
              </svg>
            ) : (
              <svg
                xmlns="http://www.w3.org/2000/svg"
                width="16"
                height="16"
                fill="none"
                viewBox="0 0 24 24"
                strokeWidth="2"
                stroke="currentColor"
                className="text-gray-400 shrink-0"
              >
                <path
                  strokeLinecap="round"
                  strokeLinejoin="round"
                  d="M8.625 12a.375.375 0 11-.75 0 .375.375 0 01.75 0zm0 0H8.25m4.125 0a.375.375 0 11-.75 0 .375.375 0 01.75 0zm0 0H12m4.125 0a.375.375 0 11-.75 0 .375.375 0 01.75 0zm0 0h-.375M21 12c0 4.556-4.03 8.25-9 8.25a9.764 9.764 0 01-2.555-.337A5.972 5.972 0 015.41 20.97a5.969 5.969 0 01-.474-.065 4.48 4.48 0 00.978-2.025c.09-.457-.133-.901-.467-1.226C3.93 16.178 3 14.189 3 12c0-4.556 4.03-8.25 9-8.25s9 3.694 9 8.25z"
                />
              </svg>
            )}
            {children}
          </summary>
        );
      },
      table: ({ children }: any) => (
        <div className="my-4 overflow-x-auto rounded-lg border border-gray-200">
          <table className="min-w-full text-sm">{children}</table>
        </div>
      ),
      thead: ({ children }: any) => (
        <thead className="bg-gray-50 text-xs font-medium uppercase tracking-wider text-gray-500">
          {children}
        </thead>
      ),
      tbody: ({ children }: any) => (
        <tbody className="divide-y divide-gray-100 bg-white">{children}</tbody>
      ),
      tr: ({ children }: any) => <tr>{children}</tr>,
      th: ({ children }: any) => (
        <th className="px-4 py-2.5 text-left font-semibold">{children}</th>
      ),
      td: ({ children }: any) => (
        <td className="px-4 py-2 text-gray-700">{children}</td>
      ),
    }),
    [],
  );

  return (
    <>
      <div className="space-y-4 rounded-lg border border-gray-200 bg-white p-6">
        <div className="flex items-center justify-between pb-2 border-b border-gray-100">
          <h3 className="text-lg font-semibold text-gray-900">
            Summary Result
          </h3>
          <span className="rounded-full bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-500">
            v{summary.version} · {summary.language}
          </span>
        </div>

        {/* Rendered content */}
        <div className="max-w-none">
          <Markdown
            rehypePlugins={[rehypeRaw]}
            remarkPlugins={[remarkGfm]}
            components={markdownComponents}
          >
            {processedMarkdown}
          </Markdown>
        </div>

        {/* Web sources section */}
        {webSources.length > 0 && (
          <div className="border-t border-gray-200 pt-4">
            <h4 className="text-sm font-semibold text-gray-700 mb-2">
              Web Sources
            </h4>
            <ol className="space-y-1.5 text-sm list-none">
              {webSources.map((ws, idx) => {
                const ctx = ws.source_context as Record<string, string> | null;
                return (
                  <li
                    key={idx}
                    id={`web-source-${idx + 1}`}
                    className="flex items-start gap-2 rounded px-2 py-1 transition-colors"
                  >
                    <span className="inline-flex items-center justify-center rounded-full bg-accent/10 min-w-5 h-5 text-[10px] font-bold text-accent mt-0.5">
                      {idx + 1}
                    </span>
                    {ctx?.url ? (
                      <a
                        href={ctx.url}
                        target="_blank"
                        rel="noreferrer"
                        className="text-accent underline"
                      >
                        {ctx.title || ctx.url}
                      </a>
                    ) : (
                      <span className="text-gray-500">Web source (no URL)</span>
                    )}
                    {ctx?.section && (
                      <span className="text-xs text-gray-400">
                        ({ctx.section})
                      </span>
                    )}
                  </li>
                );
              })}
            </ol>
          </div>
        )}

        {/* Utterance references legend */}
        {utteranceSources.length > 0 && (
          <div className="border-t border-gray-200 pt-4">
            <h4 className="text-sm font-semibold text-gray-700 mb-2">
              Utterance References ({utteranceSources.length})
            </h4>
            <div className="flex flex-wrap gap-1">
              {utteranceSources.map((us) => (
                <button
                  key={us.source_id}
                  onClick={() => setModalUtteranceId(us.source_id)}
                  className="rounded bg-accent/10 px-1.5 py-0.5 text-xs font-medium text-accent hover:bg-accent/20 transition-colors cursor-pointer"
                >
                  U{us.source_id}
                </button>
              ))}
            </div>
          </div>
        )}
      </div>

      {modalUtteranceId != null && (
        <TranscriptModal
          sessionNumber={sessionNumber}
          highlightUtteranceId={modalUtteranceId}
          onClose={() => setModalUtteranceId(null)}
        />
      )}
    </>
  );
}

// ---------------------------------------------------------------------------
// Transcript Modal — shows full transcript scrolled to a referenced utterance
// ---------------------------------------------------------------------------

function TranscriptModal({
  sessionNumber,
  highlightUtteranceId,
  onClose,
}: {
  sessionNumber: number;
  highlightUtteranceId: number;
  onClose: () => void;
}) {
  const scrollContainerRef = useRef<HTMLDivElement>(null);
  const highlightRef = useRef<HTMLElement>(null);

  const transcriptQuery = useQuery({
    queryKey: ["transcript-modal", sessionNumber],
    queryFn: () => fetchTranscript(sessionNumber),
  });

  // Scroll to highlighted utterance once data loads
  useEffect(() => {
    if (transcriptQuery.data && highlightRef.current) {
      // Small delay to let the DOM render
      const timer = setTimeout(() => {
        highlightRef.current?.scrollIntoView({
          behavior: "smooth",
          block: "center",
        });
      }, 100);
      return () => clearTimeout(timer);
    }
  }, [transcriptQuery.data, highlightUtteranceId]);

  // Close on ESC key
  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") onClose();
    }
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [onClose]);

  let lastDay: number | null = null;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50"
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="relative flex max-h-[90vh] w-full max-w-3xl flex-col rounded-lg bg-white shadow-xl">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-gray-200 px-6 py-4">
          <div>
            <h3 className="text-lg font-semibold">
              Session {sessionNumber} — Transcript
            </h3>
            <p className="text-xs text-gray-500">
              Highlighting utterance {highlightUtteranceId}
            </p>
          </div>
          <button
            onClick={onClose}
            className="rounded p-1.5 text-gray-400 hover:bg-gray-100 hover:text-gray-600"
            aria-label="Close"
          >
            <svg
              className="h-5 w-5"
              fill="none"
              stroke="currentColor"
              viewBox="0 0 24 24"
            >
              <path
                strokeLinecap="round"
                strokeLinejoin="round"
                strokeWidth={2}
                d="M6 18L18 6M6 6l12 12"
              />
            </svg>
          </button>
        </div>

        {/* Scrollable transcript body */}
        <div ref={scrollContainerRef} className="overflow-y-auto px-6 py-4">
          {transcriptQuery.isLoading && (
            <p className="text-sm text-gray-500">Loading transcript…</p>
          )}
          {transcriptQuery.isError && (
            <p className="text-sm text-red-600">Failed to load transcript.</p>
          )}
          {transcriptQuery.data && (
            <div className="space-y-3">
              {transcriptQuery.data.utterances.map((utterance) => {
                const dayHeader = utterance.day_order !== lastDay;
                lastDay = utterance.day_order;
                const isHighlighted = utterance.id === highlightUtteranceId;
                const speaker =
                  utterance.member_name ??
                  utterance.speaker_label ??
                  "Unknown speaker";
                return (
                  <div key={utterance.id} className="space-y-3">
                    {dayHeader && (
                      <div className="sticky top-0 z-10 rounded border border-gray-200 bg-gray-50 px-4 py-2 text-sm font-medium text-gray-700">
                        Day {utterance.day_order}
                      </div>
                    )}
                    <article
                      ref={isHighlighted ? highlightRef : undefined}
                      id={`utterance-${utterance.id}`}
                      className={`rounded border p-4 transition-colors ${
                        isHighlighted
                          ? "border-accent ring-2 ring-accent/30 bg-accent/5"
                          : "border-gray-200"
                      }`}
                    >
                      <div className="flex flex-wrap items-start justify-between gap-3">
                        <div>
                          <div className="text-sm font-semibold text-gray-900">
                            {speaker}
                          </div>
                          <div className="mt-1 flex flex-wrap gap-2 text-xs text-gray-500">
                            <span>#{utterance.utterance_seq}</span>
                            {utterance.member_party && (
                              <span>{utterance.member_party}</span>
                            )}
                            {utterance.speaker_role && (
                              <span>{utterance.speaker_role}</span>
                            )}
                            {utterance.started_at && (
                              <span>
                                {new Date(
                                  utterance.started_at,
                                ).toLocaleString()}
                              </span>
                            )}
                          </div>
                          {utterance.agenda_title && (
                            <div className="mt-2 text-xs font-medium uppercase tracking-wide text-gray-500">
                              {utterance.agenda_title}
                            </div>
                          )}
                        </div>
                        <a
                          href={utterance.source_speech_url}
                          target="_blank"
                          rel="noreferrer"
                          className="text-xs text-accent underline"
                        >
                          source
                        </a>
                      </div>
                      <p className="mt-3 whitespace-pre-wrap text-sm leading-6 text-gray-800">
                        {utterance.text}
                      </p>
                    </article>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
