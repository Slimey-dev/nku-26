import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Card } from "../components/Card";
import { Badge } from "../components/Badge";
import { EmptyState } from "../components/EmptyState";

interface SessionItem {
  term_number: number;
  session_number: number;
  status: string;
  started_at: string | null;
  ended_at: string | null;
  source_url: string;
}

interface VoteItem {
  id: number;
  vote_number: number;
  title: string;
  result_label: string;
  result_passed: boolean;
}

function formatDate(d: string | null) {
  if (!d) return "—";
  return new Date(d).toLocaleDateString("cs-CZ", {
    day: "numeric",
    month: "long",
    year: "numeric",
  });
}

function sessionStatusBadge(status: string) {
  switch (status) {
    case "completed":
      return <Badge variant="green">Ukončená</Badge>;
    case "running":
      return <Badge variant="blue">Probíhá</Badge>;
    default:
      return <Badge variant="gray">{status ?? "—"}</Badge>;
  }
}

export function HomePage() {
  const sessions = useQuery<{ sessions: SessionItem[] }>({
    queryKey: ["sessions", "home"],
    queryFn: () =>
      fetch("/v1/sessions?limit=5&offset=0").then((r) => r.json()),
  });

  const latestSession = sessions.data?.sessions?.[0];

  const votes = useQuery<{ votes: VoteItem[] }>({
    queryKey: ["votes-home", latestSession?.session_number],
    queryFn: () =>
      fetch(
        `/v1/sessions/${latestSession!.session_number}/votes`,
      ).then((r) => r.json()),
    enabled: !!latestSession,
  });

  return (
    <div className="space-y-8">
      {/* Hero */}
      <div>
        <h1 className="text-3xl font-bold text-gray-900">
          Přehled jednání Poslanecké sněmovny
        </h1>
        <p className="mt-2 text-gray-500">
          Aktuální schůze, hlasování a AI shrnutí parlamentních jednání.
        </p>
      </div>

      {/* Poslední schůze */}
      <section>
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-xl font-semibold text-gray-800">
            Poslední schůze
          </h2>
          <Link
            to="/schuze"
            className="text-sm text-accent hover:underline"
          >
            Zobrazit vše →
          </Link>
        </div>

        {sessions.isLoading && (
          <div className="space-y-3">
            {[1, 2, 3].map((i) => (
              <div
                key={i}
                className="h-24 animate-pulse rounded-lg bg-gray-100"
              />
            ))}
          </div>
        )}

        {sessions.data?.sessions?.length === 0 && (
          <EmptyState description="Zatím nebyly naingestovány žádné schůze." />
        )}

        <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {sessions.data?.sessions?.map((s) => (
            <Link
              key={s.session_number}
              to="/schuze/$sessionNumber"
              params={{ sessionNumber: String(s.session_number) }}
              className="block transition-shadow hover:shadow-md"
            >
              <Card>
                <div className="flex items-start justify-between">
                  <div>
                    <h3 className="text-lg font-semibold">
                      Schůze č. {s.session_number}
                    </h3>
                    <p className="mt-1 text-sm text-gray-500">
                      {formatDate(s.started_at)}
                      {s.ended_at && ` — ${formatDate(s.ended_at)}`}
                    </p>
                  </div>
                  {sessionStatusBadge(s.status)}
                </div>
                <p className="mt-3 text-xs text-gray-400">
                  {s.term_number}. volební období
                </p>
              </Card>
            </Link>
          ))}
        </div>
      </section>

      {/* Poslední hlasování */}
      {latestSession && (
        <section>
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-xl font-semibold text-gray-800">
              Poslední hlasování (schůze č. {latestSession.session_number})
            </h2>
            <Link
              to="/schuze/$sessionNumber"
              params={{
                sessionNumber: String(latestSession.session_number),
              }}
              className="text-sm text-accent hover:underline"
            >
              Detail schůze →
            </Link>
          </div>

          {votes.isLoading && (
            <div className="h-32 animate-pulse rounded-lg bg-gray-100" />
          )}

          {votes.data?.votes?.length === 0 && (
            <p className="text-sm text-gray-400">
              Pro tuto schůzi zatím nejsou data o hlasování.
            </p>
          )}

          <div className="space-y-2">
            {votes.data?.votes?.slice(0, 8).map((v) => (
              <Link
                key={v.id}
                to="/hlasovani/$voteId"
                params={{ voteId: String(v.id) }}
                className="flex items-center justify-between rounded-lg border p-3 transition-colors hover:bg-gray-50"
              >
                <div className="min-w-0 flex-1">
                  <span className="mr-2 text-xs text-gray-400">
                    #{v.vote_number}
                  </span>
                  <span className="text-sm text-gray-700">{v.title}</span>
                </div>
                <Badge variant={v.result_passed ? "green" : "red"}>
                  {v.result_passed ? "Přijato" : "Zamítnuto"}
                </Badge>
              </Link>
            ))}
          </div>
        </section>
      )}

      {/* Quick links */}
      <section className="grid gap-4 md:grid-cols-4">
        {[
          { to: "/schuze", label: "Schůze", icon: "", desc: "Přehled jednání" },
          { to: "/poslanci", label: "Poslanci", icon: "", desc: "Profily poslanců" },
          { to: "/hlasovani", label: "Hlasování", icon: "", desc: "Výsledky hlasování" },
          { to: "/mapa", label: "Mapa sezení", icon: "", desc: "Zasedací pořádek" },
        ].map((item) => (
          <Link key={item.to} to={item.to} className="group">
            <Card className="text-center transition-shadow group-hover:shadow-md">
              <div className="text-3xl">{item.icon}</div>
              <h3 className="mt-2 font-semibold text-gray-800">
                {item.label}
              </h3>
              <p className="text-xs text-gray-400">{item.desc}</p>
            </Card>
          </Link>
        ))}
      </section>
    </div>
  );
}
