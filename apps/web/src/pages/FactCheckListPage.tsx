import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Card } from "../components/Card";
import { Badge } from "../components/Badge";
import { EmptyState } from "../components/EmptyState";

/**
 * FactCheckListPage — shows fact-checks from a selected session.
 * A global /v1/fact-checks endpoint doesn't exist yet, so we
 * show a session picker (same pattern as VoteListPage).
 */

interface SessionItem {
  session_number: number;
  term_number: number;
}

interface FactCheckItem {
  id: number;
  utterance_id: number;
  speaker_name: string;
  claim_text: string;
  verdict: string;
  explanation: string;
  sources: string;
  model: string;
  created_at: string;
}

function verdictBadge(verdict: string) {
  switch (verdict) {
    case "true":
      return <Badge variant="green">Pravda</Badge>;
    case "false":
      return <Badge variant="red">Nepravda</Badge>;
    case "misleading":
      return <Badge variant="yellow">Zavádějící</Badge>;
    case "unverifiable":
      return <Badge variant="gray">Neověřitelné</Badge>;
    default:
      return <Badge>{verdict}</Badge>;
  }
}

const VERDICT_FILTERS = [
  { key: null, label: "Vše" },
  { key: "true", label: "Pravda" },
  { key: "false", label: "Nepravda" },
  { key: "misleading", label: "Zavádějící" },
  { key: "unverifiable", label: "Neověřitelné" },
] as const;

export function FactCheckListPage() {
  const [selectedSession, setSelectedSession] = useState<number | null>(null);
  const [verdictFilter, setVerdictFilter] = useState<string | null>(null);

  const sessions = useQuery<{ sessions: SessionItem[] }>({
    queryKey: ["sessions-for-fc"],
    queryFn: () =>
      fetch("/v1/sessions?limit=200&offset=0").then((r) => r.json()),
  });

  if (
    selectedSession === null &&
    sessions.data?.sessions &&
    sessions.data.sessions.length > 0
  ) {
    setSelectedSession(sessions.data.sessions[0].session_number);
  }

  const factChecks = useQuery<{ fact_checks: FactCheckItem[] }>({
    queryKey: ["factchecks-list", selectedSession],
    queryFn: () =>
      fetch(
        `/v1/sessions/${selectedSession}/fact-checks?limit=200&offset=0`,
      ).then((r) => r.json()),
    enabled: selectedSession !== null,
  });

  const filtered = factChecks.data?.fact_checks?.filter(
    (fc) => !verdictFilter || fc.verdict === verdictFilter,
  );

  return (
    <div>
      <h1 className="mb-2 text-2xl font-bold text-gray-900">Fact-checky</h1>
      <p className="mb-6 text-sm text-gray-500">
        AI ověření výroků poslanců z parlamentních jednání
      </p>

      {/* Session picker */}
      <div className="mb-4">
        <label className="mb-1 block text-sm font-medium text-gray-600">
          Schůze
        </label>
        <select
          value={selectedSession ?? ""}
          onChange={(e) =>
            setSelectedSession(
              e.target.value ? Number(e.target.value) : null,
            )
          }
          className="rounded border border-gray-300 px-3 py-2 text-sm"
        >
          {!sessions.data?.sessions && (
            <option value="">Načítání…</option>
          )}
          {sessions.data?.sessions?.map((s) => (
            <option key={s.session_number} value={s.session_number}>
              Schůze č. {s.session_number}
            </option>
          ))}
        </select>
      </div>

      {/* Verdict filter */}
      <div className="mb-6 flex flex-wrap gap-2">
        {VERDICT_FILTERS.map((f) => (
          <button
            key={f.key ?? "all"}
            onClick={() => setVerdictFilter(f.key)}
            className={
              verdictFilter === f.key
                ? "rounded-full bg-accent px-3 py-1 text-xs font-medium text-white"
                : "rounded-full border border-gray-300 px-3 py-1 text-xs text-gray-600 hover:bg-gray-50"
            }
          >
            {f.label}
          </button>
        ))}
      </div>

      {factChecks.isLoading && (
        <div className="space-y-3">
          {[1, 2, 3].map((i) => (
            <div
              key={i}
              className="h-32 animate-pulse rounded-lg bg-gray-100"
            />
          ))}
        </div>
      )}

      {!factChecks.isLoading && (!filtered || filtered.length === 0) && (
        <EmptyState
          title="Žádné fact-checky"
          description="Pro vybranou schůzi zatím nebyly vygenerovány žádné fact-checky."
        />
      )}

      <div className="space-y-4">
        {filtered?.map((fc) => (
          <Card key={fc.id}>
            <div className="mb-2 flex items-start justify-between gap-3">
              <span className="text-sm font-medium text-gray-800">
                {fc.speaker_name}
              </span>
              {verdictBadge(fc.verdict)}
            </div>
            <blockquote className="border-l-2 border-gray-200 pl-3 text-sm italic text-gray-600">
              „{fc.claim_text}"
            </blockquote>
            <p className="mt-2 text-sm text-gray-700">{fc.explanation}</p>
            <p className="mt-2 text-xs text-gray-400">
              Model: {fc.model} ·{" "}
              {new Date(fc.created_at).toLocaleDateString("cs-CZ")}
            </p>
          </Card>
        ))}
      </div>
    </div>
  );
}
