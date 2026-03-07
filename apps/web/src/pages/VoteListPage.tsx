import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Badge } from "../components/Badge";
import { EmptyState } from "../components/EmptyState";

/**
 * VoteListPage — shows votes from a selected session.
 * A global /v1/votes endpoint doesn't exist yet, so we show
 * a session picker and fetch per-session votes.
 */

interface SessionItem {
  session_number: number;
  term_number: number;
  status: string;
}

interface VoteItem {
  id: number;
  vote_number: number;
  title: string;
  agenda_title: string | null;
  result_label: string;
  result_passed: boolean;
  yes_count: number;
  no_count: number;
}

export function VoteListPage() {
  const [selectedSession, setSelectedSession] = useState<number | null>(null);

  const sessions = useQuery<{ sessions: SessionItem[] }>({
    queryKey: ["sessions-for-votes"],
    queryFn: () =>
      fetch("/v1/sessions?limit=200&offset=0").then((r) => r.json()),
  });

  // Auto-select first session
  if (
    selectedSession === null &&
    sessions.data?.sessions &&
    sessions.data.sessions.length > 0
  ) {
    setSelectedSession(sessions.data.sessions[0].session_number);
  }

  const votes = useQuery<{ votes: VoteItem[] }>({
    queryKey: ["votes-list", selectedSession],
    queryFn: () =>
      fetch(`/v1/sessions/${selectedSession}/votes`).then((r) =>
        r.json(),
      ),
    enabled: selectedSession !== null,
  });

  return (
    <div>
      <h1 className="mb-2 text-2xl font-bold text-gray-900">Hlasování</h1>
      <p className="mb-6 text-sm text-gray-500">
        Přehled hlasování dle schůzí Poslanecké sněmovny
      </p>

      {/* Session picker */}
      <div className="mb-6">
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

      {votes.isLoading && (
        <div className="space-y-2">
          {[1, 2, 3, 4, 5].map((i) => (
            <div
              key={i}
              className="h-14 animate-pulse rounded-lg bg-gray-100"
            />
          ))}
        </div>
      )}

      {!votes.isLoading &&
        (!votes.data?.votes || votes.data.votes.length === 0) && (
          <EmptyState
            title="Žádná hlasování"
            description="Pro vybranou schůzi nejsou zatím data o hlasování."
          />
        )}

      <div className="space-y-2">
        {votes.data?.votes?.map((v) => (
          <Link
            key={v.id}
            to="/hlasovani/$voteId"
            params={{ voteId: String(v.id) }}
            className="flex items-center justify-between rounded-lg border p-3 transition-colors hover:bg-gray-50"
          >
            <div className="min-w-0 flex-1">
              <span className="mr-2 text-xs font-medium text-gray-400">
                #{v.vote_number}
              </span>
              <span className="text-sm text-gray-800">{v.title}</span>
              {v.agenda_title && (
                <p className="mt-0.5 truncate text-xs text-gray-400">
                  {v.agenda_title}
                </p>
              )}
            </div>
            <div className="ml-3 flex items-center gap-3">
              <span className="text-xs text-gray-400">
                {v.yes_count}:{v.no_count}
              </span>
              <Badge variant={v.result_passed ? "green" : "red"}>
                {v.result_passed ? "Přijato" : "Zamítnuto"}
              </Badge>
            </div>
          </Link>
        ))}
      </div>
    </div>
  );
}
