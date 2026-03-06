import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";

const CURRENT_TERM = 10;

interface SessionItem {
  term_number: number;
  session_number: number;
  status?: string | null;
  started_at?: string;
  ended_at?: string;
  source_url: string;
}

interface SessionListResponse {
  sessions: SessionItem[];
}

interface SessionCompleteness {
  has_ingest_run: boolean;
  status: string;
  pages_total: number;
  pages_failed: number;
  parser_version?: string | null;
  source_root_url?: string | null;
  error?: string | null;
  started_at?: string | null;
  finished_at?: string | null;
}

interface SessionUtteranceItem {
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

interface SessionUtterancesResponse {
  term_number: number;
  session_number: number;
  utterance_count: number;
  day_count: number;
  completeness: SessionCompleteness;
  utterances: SessionUtteranceItem[];
}

async function fetchSessions(): Promise<SessionListResponse> {
  const res = await fetch("/v1/sessions?limit=200&offset=0");
  if (!res.ok) throw new Error(`HTTP ${res.status}`);
  return res.json();
}

async function fetchTranscript(
  sessionNumber: number,
): Promise<SessionUtterancesResponse> {
  const res = await fetch(`/v1/sessions/${sessionNumber}/utterances`);
  if (!res.ok) {
    const text = await res.text();
    throw new Error(text || `HTTP ${res.status}`);
  }
  return res.json();
}

export function SessionTranscriptBrowserPage() {
  const [selectedSessionNumber, setSelectedSessionNumber] = useState<
    number | null
  >(null);
  const [search, setSearch] = useState("");

  const sessionsQuery = useQuery({
    queryKey: ["sessions-browser"],
    queryFn: fetchSessions,
  });

  const currentTermSessions = useMemo(() => {
    const sessions = sessionsQuery.data?.sessions ?? [];
    return sessions.filter((session) => session.term_number === CURRENT_TERM);
  }, [sessionsQuery.data]);

  const filteredSessions = useMemo(() => {
    const query = search.trim().toLowerCase();
    if (!query) return currentTermSessions;
    return currentTermSessions.filter((session) => {
      return (
        String(session.session_number).includes(query) ||
        (session.status ?? "").toLowerCase().includes(query)
      );
    });
  }, [currentTermSessions, search]);

  useEffect(() => {
    if (selectedSessionNumber == null && currentTermSessions.length > 0) {
      setSelectedSessionNumber(currentTermSessions[0].session_number);
    }
  }, [currentTermSessions, selectedSessionNumber]);

  const transcriptQuery = useQuery({
    queryKey: ["session-transcript", selectedSessionNumber],
    queryFn: () => fetchTranscript(selectedSessionNumber!),
    enabled: selectedSessionNumber != null,
  });

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold">Session Transcripts</h2>
        <p className="text-sm text-gray-500">
          Browse imported schůze for the current term and inspect the full
          transcript with ingest completeness metadata.
        </p>
      </div>

      <div className="rounded border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
        This browser currently shows current-term sessions only: term{" "}
        {CURRENT_TERM}.
      </div>

      <div className="grid gap-6 lg:grid-cols-[20rem_minmax(0,1fr)]">
        <section className="space-y-4">
          <div className="space-y-2 rounded border border-gray-200 p-4">
            <label className="flex flex-col gap-1 text-sm font-medium">
              Filter schůze
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="e.g. 11"
                className="rounded border border-gray-300 px-3 py-2 text-sm"
              />
            </label>
          </div>

          <div className="overflow-hidden rounded border border-gray-200">
            <div className="border-b border-gray-200 bg-gray-50 px-4 py-3 text-sm font-medium text-gray-700">
              Current-Term Schůze
            </div>
            <div className="max-h-[70vh] overflow-y-auto">
              {sessionsQuery.isLoading && (
                <p className="p-4 text-sm text-gray-500">Loading sessions…</p>
              )}
              {sessionsQuery.isError && (
                <p className="p-4 text-sm text-red-700">
                  {sessionsQuery.error.message}
                </p>
              )}
              {!sessionsQuery.isLoading &&
                !sessionsQuery.isError &&
                filteredSessions.length === 0 && (
                  <p className="p-4 text-sm text-gray-500">
                    No sessions matched the current filter.
                  </p>
                )}
              {filteredSessions.map((session) => {
                const isSelected =
                  session.session_number === selectedSessionNumber;
                return (
                  <button
                    key={`${session.term_number}-${session.session_number}`}
                    type="button"
                    onClick={() =>
                      setSelectedSessionNumber(session.session_number)
                    }
                    className={`block w-full border-b border-gray-100 px-4 py-3 text-left text-sm hover:bg-gray-50 ${
                      isSelected ? "bg-blue-50" : "bg-white"
                    }`}
                  >
                    <div className="flex items-center justify-between gap-3">
                      <span className="font-medium">
                        Schůze {session.session_number}
                      </span>
                      <span className="text-xs text-gray-500">
                        term {session.term_number}
                      </span>
                    </div>
                    {session.started_at && (
                      <div className="mt-1 text-xs text-gray-500">
                        {new Date(session.started_at).toLocaleDateString()}
                      </div>
                    )}
                    {session.status && (
                      <div className="mt-2 text-xs text-gray-600">
                        status: {session.status}
                      </div>
                    )}
                  </button>
                );
              })}
            </div>
          </div>
        </section>

        <section className="space-y-4">
          {selectedSessionNumber == null ? (
            <div className="rounded border border-gray-200 p-6 text-sm text-gray-500">
              Select a session to load the transcript.
            </div>
          ) : transcriptQuery.isLoading ? (
            <div className="rounded border border-gray-200 p-6 text-sm text-gray-500">
              Loading transcript…
            </div>
          ) : transcriptQuery.isError ? (
            <div className="rounded border border-red-200 bg-red-50 p-6 text-sm text-red-700">
              {transcriptQuery.error.message}
            </div>
          ) : transcriptQuery.data ? (
            <TranscriptPanel data={transcriptQuery.data} />
          ) : null}
        </section>
      </div>
    </div>
  );
}

function TranscriptPanel({ data }: { data: SessionUtterancesResponse }) {
  const showWarning =
    !data.completeness.has_ingest_run ||
    data.completeness.pages_failed > 0 ||
    data.utterance_count === 0 ||
    ["failed", "terminated"].includes(data.completeness.status);
  const ingestRunLabel = formatIngestRunLabel(data.completeness);

  let lastDay: number | null = null;

  return (
    <div className="space-y-4">
      <div className="rounded border border-gray-200 p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-lg font-semibold">
              Schůze {data.session_number}
            </h3>
            <p className="text-sm text-gray-500">
              {data.utterance_count} utterances across {data.day_count} day
              {data.day_count === 1 ? "" : "s"}
            </p>
          </div>
          <StatusBadge status={data.completeness.status} />
        </div>

        <div className="mt-4 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
          <MetricCard label="Ingest run" value={ingestRunLabel} />
          <MetricCard
            label="Pages"
            value={`${data.completeness.pages_total}`}
          />
          <MetricCard
            label="Pages failed"
            value={`${data.completeness.pages_failed}`}
          />
          <MetricCard
            label="Parser"
            value={data.completeness.parser_version ?? "n/a"}
          />
        </div>

        {showWarning && (
          <div className="mt-4 rounded border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
            {!data.completeness.has_ingest_run && (
              <div>No ingest run found for this session.</div>
            )}
            {data.completeness.pages_failed > 0 && (
              <div>
                This session has failed ingest pages. Review the transcript
                carefully.
              </div>
            )}
            {data.utterance_count === 0 && (
              <div>No utterances were returned for this session.</div>
            )}
            {["failed", "terminated"].includes(data.completeness.status) && (
              <div>The latest ingest did not complete successfully.</div>
            )}
            {data.completeness.error && (
              <div className="mt-1">Error: {data.completeness.error}</div>
            )}
          </div>
        )}

        {data.completeness.source_root_url && (
          <a
            href={data.completeness.source_root_url}
            target="_blank"
            rel="noreferrer"
            className="mt-4 inline-block text-sm text-accent underline"
          >
            Open source reference
          </a>
        )}
      </div>

      <div className="space-y-3">
        {data.utterances.map((utterance) => {
          const dayHeader = utterance.day_order !== lastDay;
          lastDay = utterance.day_order;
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
              <article className="rounded border border-gray-200 p-4">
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
                          {new Date(utterance.started_at).toLocaleString()}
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
    </div>
  );
}

function MetricCard({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded border border-gray-200 bg-gray-50 px-3 py-2">
      <div className="text-xs uppercase tracking-wide text-gray-500">
        {label}
      </div>
      <div className="mt-1 text-sm font-medium text-gray-900">{value}</div>
    </div>
  );
}

function formatIngestRunLabel(completeness: SessionCompleteness) {
  if (!completeness.has_ingest_run) {
    return "missing";
  }

  const ingestDate = completeness.finished_at ?? completeness.started_at;
  if (!ingestDate) {
    return "date unavailable";
  }

  return new Date(ingestDate).toLocaleString();
}

function StatusBadge({ status }: { status: string }) {
  const classes: Record<string, string> = {
    completed: "bg-green-100 text-green-800",
    running: "bg-blue-100 text-blue-800",
    queued: "bg-yellow-100 text-yellow-800",
    failed: "bg-red-100 text-red-800",
    terminated: "bg-orange-100 text-orange-800",
    missing: "bg-gray-100 text-gray-700",
  };
  return (
    <span
      className={`rounded-full px-2.5 py-1 text-xs font-medium ${classes[status] ?? classes.missing}`}
    >
      {status}
    </span>
  );
}
