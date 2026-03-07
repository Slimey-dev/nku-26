import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";

interface Session {
  id: string;
  session_number: number;
  term_number: number;
}

interface Summary {
  content_markdown: string;
}

export function SessionsListPage() {
  const { data: sessions, isLoading: isLoadingSessions } = useQuery<Session[]>({
    queryKey: ["sessions-all"],
    queryFn: async () => {
      const res = await fetch("/v1/sessions?limit=100");
      if (!res.ok) throw new Error("Failed to fetch sessions");
      const data = await res.json();
      return (data.sessions || []).sort(
        (a: any, b: any) => b.session_number - a.session_number,
      );
    },
  });

  return (
    <div className="flex flex-col items-center">
      <section className="w-full bg-skin px-4 py-12 md:py-20">
        <div className="container mx-auto max-w-4xl text-center">
          <h1 className="font-serif text-4xl font-bold leading-tight text-text-primary md:text-5xl">
            Všechny schůze
          </h1>
          <p className="mx-auto mt-4 max-w-2xl text-lg font-medium text-text-muted">
            Přehled všech zpracovaných jednání Poslanecké Sněmovny
          </p>
        </div>
      </section>

      <section className="w-full bg-skin-light px-4 py-12">
        <div className="container mx-auto max-w-4xl flex flex-col gap-8">
          {isLoadingSessions ? (
            <div className="text-center text-text-muted">Načítání...</div>
          ) : sessions && sessions.length > 0 ? (
            sessions.map((session) => (
              <SessionCard key={session.id} session={session} />
            ))
          ) : (
            <div className="text-center text-text-muted">
              Zatím nebyly zpracovány žádné schůze.
            </div>
          )}
        </div>
      </section>
    </div>
  );
}

function SessionCard({ session }: { session: Session }) {
  const { data: summary, isLoading: isLoadingSummary } = useQuery<Summary>({
    queryKey: ["summary", session.session_number],
    queryFn: async () => {
      const res = await fetch(
        `/v1/sessions/${session.session_number}/summary?type=session`,
      );
      if (!res.ok) {
        if (res.status === 404) return null;
        throw new Error("Failed to fetch summary");
      }
      return res.json();
    },
  });

  const tldr = (() => {
    const md = summary?.content_markdown;
    if (!md) return null;
    const m = md.match(/## TL;DR\n([\s\S]*?)(?=\n## |\n---|\Z)/);
    return m ? m[1].trim() : null;
  })();

  return (
    <Link
      to="/schuze/$id"
      params={{ id: String(session.session_number) }}
      className="block w-full group cursor-pointer"
    >
      <article className="relative rounded-sm border border-skin-dark bg-skin p-6 md:p-8 shadow-sm transition-all duration-300 group-hover:shadow-md group-hover:-translate-y-1 group-hover:border-accent/40">
        <div className="absolute -top-4 left-6 md:left-8 inline-flex items-center rounded-full border border-skin-dark bg-skin-light px-4 py-1.5 text-sm font-semibold uppercase tracking-wider text-accent shadow-sm transition-colors group-hover:border-accent/40 group-hover:bg-accent group-hover:text-skin-light">
          Schůze č. {session.session_number}
        </div>

        {isLoadingSummary ? (
          <p className="mt-2 text-base leading-relaxed text-text-muted animate-pulse">
            Načítání shrnutí…
          </p>
        ) : tldr ? (
          <p className="mt-2 text-base leading-relaxed text-text-primary line-clamp-4">
            {tldr}
          </p>
        ) : (
          <p className="mt-2 text-base leading-relaxed text-text-muted italic">
            Shrnutí této schůze zatím není k dispozici.
          </p>
        )}

        <div className="mt-6 flex justify-end">
          <span className="inline-flex items-center text-sm text-accent font-semibold group-hover:underline decoration-2 underline-offset-4">
            Zobrazit detaily{" "}
            <span className="ml-2 group-hover:translate-x-1 transition-transform">
              &rarr;
            </span>
          </span>
        </div>
      </article>
    </Link>
  );
}
