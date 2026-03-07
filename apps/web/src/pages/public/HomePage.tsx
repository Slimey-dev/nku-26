import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";

interface Session {
  id: string;
  session_number: number;
  term_number: number;
}

interface Summary {
  content_markdown: string;
  tldr: string;
}

export function HomePage() {
  const { data: sessions } = useQuery<Session[]>({
    queryKey: ["sessions-latest"],
    queryFn: async () => {
      const res = await fetch("/v1/sessions");
      if (!res.ok) throw new Error("Failed to fetch sessions");
      const data = await res.json();
      return (data.sessions || []).sort(
        (a: any, b: any) => b.session_number - a.session_number,
      );
    },
  });

  const latestSession = sessions?.[0];

  const { data: latestSummary, isLoading: isLoadingSummary } =
    useQuery<Summary>({
      queryKey: ["summary", latestSession?.session_number],
      queryFn: async () => {
        if (!latestSession) return null;
        const res = await fetch(
          `/v1/sessions/${latestSession.session_number}/summary?type=session`,
        );
        if (!res.ok) {
          if (res.status === 404) return null;
          throw new Error("Failed to fetch summary");
        }
        return res.json();
      },
      enabled: !!latestSession,
    });

  const tldr = (() => {
    const md = latestSummary?.content_markdown;
    if (!md) return null;
    const m = md.match(/## TL;DR\n([\s\S]*?)(?=\n## |\n---|\Z)/);
    return m ? m[1].trim() : null;
  })();

  return (
    <div className="flex flex-col items-center">
      {/* Hero Section */}
      <section className="w-full bg-skin px-4 py-20 md:py-32">
        <div className="container mx-auto max-w-4xl text-center">
          <h1 className="mb-6 font-serif text-5xl font-bold leading-tight text-text-primary md:text-7xl">
            Složitá politika. <br />
            <span className="text-accent italic">Srozumitelně.</span>
          </h1>
          <p className="mx-auto mb-10 max-w-2xl text-lg font-medium leading-relaxed text-text-muted md:text-xl">
            Využíváme umělou inteligenci k čtení, analýze a shrnutí zdlouhavých
            jednání Poslanecké Sněmovny. Děláme z desítek hodin mluveného slova
            fakta, kterým porozumí každý.
          </p>
          <a
            href="#posledni-shrnuti"
            className="inline-flex items-center justify-center border border-accent bg-accent px-8 py-3 text-sm font-semibold uppercase tracking-wide text-skin-light transition-colors hover:bg-accent-dark hover:text-white"
          >
            Přečíst nejnovější shrnutí &darr;
          </a>
        </div>
      </section>

      {/* About / Manifesto Section */}
      <section
        id="o-projektu"
        className="w-full border-t border-skin-dark bg-skin-light px-4 py-20"
      >
        <div className="container mx-auto max-w-5xl">
          <div className="mb-12 text-center">
            <h2 className="font-serif text-3xl font-bold text-text-primary">
              Naše Mise
            </h2>
            <div className="mx-auto mt-4 h-1 w-16 bg-accent"></div>
          </div>
          <div className="grid grid-cols-1 gap-12 md:grid-cols-3">
            <div className="flex flex-col items-center text-center">
              <span className="mb-4 text-4xl">⏱</span>
              <h3 className="mb-2 font-serif text-xl font-bold text-text-primary">
                Šetříme váš čas
              </h3>
              <p className="text-text-muted leading-relaxed">
                Jednání sněmovny trvají často desítky hodin. Náš systém
                vygeneruje čitelné a strukturované shrnutí během několika minut.
              </p>
            </div>
            <div className="flex flex-col items-center text-center">
              <span className="mb-4 text-4xl">⚖️</span>
              <h3 className="mb-2 font-serif text-xl font-bold text-text-primary">
                Nestranný pohled
              </h3>
              <p className="text-text-muted leading-relaxed">
                Shrnutí zpracovávají pokročilé AI modely, které jsou nastaveny k
                reportování čistých faktů bez politického zabarvení či emocí.
              </p>
            </div>
            <div className="flex flex-col items-center text-center">
              <span className="mb-4 text-4xl">🔍</span>
              <h3 className="mb-2 font-serif text-xl font-bold text-text-primary">
                Fakta pod kontrolou
              </h3>
              <p className="text-text-muted leading-relaxed">
                Vyzdvihujeme sporná tvrzení z rozprav a obohacujeme kontext. Už
                vás nebudou tahat za nos.
              </p>
            </div>
          </div>
        </div>
      </section>

      {/* Latest Summary Section */}
      <section id="posledni-shrnuti" className="w-full bg-skin px-4 py-20">
        <div className="container mx-auto max-w-4xl">
          <div className="text-center">
            <h2 className="font-serif text-4xl font-bold text-text-primary mb-12">
              Nejnovější dění ve Sněmovně
            </h2>
          </div>

          <Link
            to="/schuze/$id"
            params={{ id: String(latestSession?.session_number ?? "11") }}
            className="block mx-auto max-w-3xl group cursor-pointer"
          >
            <article className="relative rounded-sm border border-skin-dark bg-skin-light p-8 md:p-12 shadow-sm transition-all duration-300 group-hover:shadow-md group-hover:-translate-y-1 group-hover:border-accent/40">
              <div className="absolute -top-4 left-8 md:left-12 inline-flex items-center rounded-full border border-skin-dark bg-skin-light px-4 py-1.5 text-sm font-semibold uppercase tracking-wider text-accent shadow-sm transition-colors group-hover:border-accent/40 group-hover:bg-accent group-hover:text-skin-light">
                Schůze č. {latestSession?.session_number ?? "..."}
              </div>
              {isLoadingSummary ? (
                <p className="text-lg leading-relaxed text-text-muted animate-pulse">
                  Načítání shrnutí…
                </p>
              ) : tldr ? (
                <p className="text-lg leading-relaxed text-text-primary">
                  {tldr}
                </p>
              ) : (
                <p className="text-lg leading-relaxed text-text-muted italic">
                  Shrnutí zatím není k dispozici.
                </p>
              )}
              <div className="mt-8 flex justify-end">
                <span className="inline-flex items-center text-accent font-semibold group-hover:underline decoration-2 underline-offset-4">
                  Zobrazit celé shrnutí{" "}
                  <span className="ml-2 group-hover:translate-x-1 transition-transform">
                    &rarr;
                  </span>
                </span>
              </div>
            </article>
          </Link>
        </div>
      </section>
    </div>
  );
}
