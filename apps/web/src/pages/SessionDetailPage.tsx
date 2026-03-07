import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Card } from "../components/Card";
import { Badge } from "../components/Badge";
import { Tabs } from "../components/Tabs";
import { SimpleMarkdown } from "../components/SimpleMarkdown";
import { EmptyState } from "../components/EmptyState";

interface SessionDay {
  day_order: number;
  day_date: string;
  source_url: string;
}

interface SummaryResponse {
  session_number: number;
  type: string;
  language: string;
  version: number;
  content_markdown: string;
  content_json: unknown;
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
  abstain_count: number;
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

const SUMMARY_TYPES = [
  { key: "session" as const, label: "Celé jednání" },
  { key: "day" as const, label: "Po dnech" },
  { key: "agenda" as const, label: "Dle bodů" },
  { key: "speaker" as const, label: "Dle řečníků" },
  { key: "vote_overview" as const, label: "Hlasování" },
];

const MAIN_TABS = [
  { key: "summary" as const, label: "Shrnutí" },
  { key: "votes" as const, label: "Hlasování" },
  { key: "factchecks" as const, label: "Fact-checky" },
];

type MainTab = (typeof MAIN_TABS)[number]["key"];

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

export function SessionDetailPage({
  sessionNumber,
}: {
  sessionNumber: string;
}) {
  const num = parseInt(sessionNumber, 10);
  const [mainTab, setMainTab] = useState<MainTab>("summary");
  const [summaryType, setSummaryType] = useState("session");

  const days = useQuery<{ days: SessionDay[] }>({
    queryKey: ["session-days", num],
    queryFn: () =>
      fetch(`/v1/sessions/${num}/days`).then((r) => r.json()),
  });

  const summary = useQuery<SummaryResponse>({
    queryKey: ["summary", num, summaryType],
    queryFn: () =>
      fetch(
        `/v1/sessions/${num}/summary?type=${summaryType}`,
      ).then((r) => {
        if (!r.ok) throw new Error("No summary");
        return r.json();
      }),
    retry: false,
  });

  const votes = useQuery<{ votes: VoteItem[] }>({
    queryKey: ["session-votes", num],
    queryFn: () =>
      fetch(`/v1/sessions/${num}/votes`).then((r) => r.json()),
    enabled: mainTab === "votes",
  });

  const factChecks = useQuery<{ fact_checks: FactCheckItem[] }>({
    queryKey: ["session-factchecks", num],
    queryFn: () =>
      fetch(
        `/v1/sessions/${num}/fact-checks?limit=100&offset=0`,
      ).then((r) => r.json()),
    enabled: mainTab === "factchecks",
  });

  return (
    <div>
      {/* Header */}
      <div className="mb-6">
        <Link to="/schuze" className="text-sm text-accent hover:underline">
          ← Zpět na seznam schůzí
        </Link>
        <h1 className="mt-2 text-2xl font-bold text-gray-900">
          Schůze č. {num}
        </h1>
        {days.data?.days && days.data.days.length > 0 && (
          <p className="mt-1 text-sm text-gray-500">
            {days.data.days.length} jednací{" "}
            {days.data.days.length === 1
              ? "den"
              : days.data.days.length < 5
                ? "dny"
                : "dnů"}
            {" · "}
            {new Date(days.data.days[0].day_date).toLocaleDateString("cs-CZ")}
            {days.data.days.length > 1 &&
              ` — ${new Date(days.data.days[days.data.days.length - 1].day_date).toLocaleDateString("cs-CZ")}`}
          </p>
        )}
      </div>

      {/* Main tabs */}
      <Tabs tabs={MAIN_TABS} active={mainTab} onChange={setMainTab} />

      <div className="mt-6">
        {/* === SUMMARY TAB === */}
        {mainTab === "summary" && (
          <div>
            <div className="mb-4 flex flex-wrap gap-2">
              {SUMMARY_TYPES.map((st) => (
                <button
                  key={st.key}
                  onClick={() => setSummaryType(st.key)}
                  className={
                    summaryType === st.key
                      ? "rounded-full bg-accent px-3 py-1 text-xs font-medium text-white"
                      : "rounded-full border border-gray-300 px-3 py-1 text-xs text-gray-600 hover:bg-gray-50"
                  }
                >
                  {st.label}
                </button>
              ))}
            </div>

            {summary.isLoading && (
              <div className="space-y-2">
                {[1, 2, 3, 4].map((i) => (
                  <div
                    key={i}
                    className="h-4 animate-pulse rounded bg-gray-100"
                    style={{ width: `${80 - i * 10}%` }}
                  />
                ))}
              </div>
            )}

            {summary.isError && (
              <EmptyState
                title="Shrnutí není k dispozici"
                description={`Pro tuto schůzi zatím nebylo vygenerováno shrnutí typu „${summaryType}".`}
              />
            )}

            {summary.data && (
              <Card>
                <div className="mb-3 flex items-center gap-2 text-xs text-gray-400">
                  <span>Verze {summary.data.version}</span>
                  <span>·</span>
                  <span>Jazyk: {summary.data.language}</span>
                </div>
                <SimpleMarkdown content={summary.data.content_markdown} />
              </Card>
            )}
          </div>
        )}

        {/* === VOTES TAB === */}
        {mainTab === "votes" && (
          <div>
            {votes.isLoading && (
              <div className="h-32 animate-pulse rounded-lg bg-gray-100" />
            )}

            {!votes.isLoading &&
              (!votes.data?.votes || votes.data.votes.length === 0) && (
                <EmptyState
                  title="Žádná hlasování"
                  description="Pro tuto schůzi nejsou zatím data o hlasování."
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
                      <p className="mt-0.5 text-xs text-gray-400 truncate">
                        {v.agenda_title}
                      </p>
                    )}
                  </div>
                  <div className="ml-3 flex items-center gap-2">
                    {v.yes_count != null && (
                      <span className="text-xs text-gray-400">
                        {v.yes_count}:{v.no_count}
                      </span>
                    )}
                    <Badge variant={v.result_passed ? "green" : "red"}>
                      {v.result_passed ? "Přijato" : "Zamítnuto"}
                    </Badge>
                  </div>
                </Link>
              ))}
            </div>
          </div>
        )}

        {/* === FACT-CHECKS TAB === */}
        {mainTab === "factchecks" && (
          <div>
            {factChecks.isLoading && (
              <div className="h-32 animate-pulse rounded-lg bg-gray-100" />
            )}

            {!factChecks.isLoading &&
              (!factChecks.data?.fact_checks ||
                factChecks.data.fact_checks.length === 0) && (
                <EmptyState
                  title="Žádné fact-checky"
                  description="Pro tuto schůzi zatím nebyly vygenerovány žádné fact-checky."
                />
              )}

            <div className="space-y-4">
              {factChecks.data?.fact_checks?.map((fc) => (
                <Card key={fc.id}>
                  <div className="mb-2 flex items-start justify-between gap-3">
                    <div>
                      <span className="text-sm font-medium text-gray-800">
                        {fc.speaker_name}
                      </span>
                    </div>
                    {verdictBadge(fc.verdict)}
                  </div>
                  <blockquote className="border-l-2 border-gray-200 pl-3 text-sm italic text-gray-600">
                    „{fc.claim_text}"
                  </blockquote>
                  <p className="mt-2 text-sm text-gray-700">
                    {fc.explanation}
                  </p>
                  <p className="mt-2 text-xs text-gray-400">
                    Model: {fc.model} ·{" "}
                    {new Date(fc.created_at).toLocaleDateString("cs-CZ")}
                  </p>
                </Card>
              ))}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
