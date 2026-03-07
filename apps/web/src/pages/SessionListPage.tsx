import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Card } from "../components/Card";
import { Badge } from "../components/Badge";
import { Pagination } from "../components/Pagination";
import { EmptyState } from "../components/EmptyState";

interface SessionItem {
  term_number: number;
  session_number: number;
  status: string;
  started_at: string | null;
  ended_at: string | null;
  source_url: string;
}

const LIMIT = 20;

function formatDate(d: string | null) {
  if (!d) return "—";
  return new Date(d).toLocaleDateString("cs-CZ", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}

export function SessionListPage() {
  const [offset, setOffset] = useState(0);

  const { data, isLoading } = useQuery<{ sessions: SessionItem[] }>({
    queryKey: ["sessions", offset],
    queryFn: () =>
      fetch(`/v1/sessions?limit=${LIMIT}&offset=${offset}`).then((r) =>
        r.json(),
      ),
  });

  return (
    <div>
      <h1 className="mb-6 text-2xl font-bold text-gray-900">Schůze</h1>

      {isLoading && (
        <div className="space-y-3">
          {[1, 2, 3, 4].map((i) => (
            <div
              key={i}
              className="h-20 animate-pulse rounded-lg bg-gray-100"
            />
          ))}
        </div>
      )}

      {!isLoading && (!data?.sessions || data.sessions.length === 0) && (
        <EmptyState
          title="Žádné schůze"
          description="Nebyly nalezeny žádné schůze. Spusťte ingest v administraci."
        />
      )}

      <div className="space-y-3">
        {data?.sessions?.map((s) => (
          <Link
            key={s.session_number}
            to="/schuze/$sessionNumber"
            params={{ sessionNumber: String(s.session_number) }}
            className="block"
          >
            <Card className="flex items-center justify-between transition-shadow hover:shadow-md">
              <div>
                <h3 className="text-lg font-semibold">
                  Schůze č. {s.session_number}
                </h3>
                <p className="text-sm text-gray-500">
                  {formatDate(s.started_at)}
                  {s.ended_at && ` — ${formatDate(s.ended_at)}`}
                </p>
                <p className="mt-1 text-xs text-gray-400">
                  {s.term_number}. volební období
                </p>
              </div>
              <div className="flex items-center gap-3">
                {s.status === "completed" ? (
                  <Badge variant="green">Ukončená</Badge>
                ) : s.status === "running" ? (
                  <Badge variant="blue">Probíhá</Badge>
                ) : (
                  <Badge variant="gray">{s.status ?? "—"}</Badge>
                )}
                <span className="text-gray-300">→</span>
              </div>
            </Card>
          </Link>
        ))}
      </div>

      {data?.sessions && data.sessions.length > 0 && (
        <Pagination
          offset={offset}
          limit={LIMIT}
          onChange={setOffset}
        />
      )}
    </div>
  );
}
