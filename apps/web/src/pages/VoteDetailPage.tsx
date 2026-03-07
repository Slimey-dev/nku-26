import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Card } from "../components/Card";
import { Badge } from "../components/Badge";
import { VoteResultBar } from "../components/VoteResultBar";
import { EmptyState } from "../components/EmptyState";

interface PartyBreakdown {
  club_name: string;
  yes: number;
  no: number;
  abstain: number;
  not_logged: number;
  excused: number;
}

interface Ballot {
  member_id: number;
  member_name: string;
  club_name: string;
  ballot_code: string;
  ballot_label: string;
}

interface VoteDetail {
  id: number;
  vote_number: number;
  session_number: number;
  title: string;
  voted_at: string | null;
  result_label: string;
  result_passed: boolean;
  yes_count: number;
  no_count: number;
  abstain_count: number;
  present_count: number;
  needed_count: number;
  excused_count: number;
  not_logged_count: number;
  party_breakdown: PartyBreakdown[];
  ballots: Ballot[];
}

const ballotColors: Record<string, string> = {
  A: "bg-green-100 text-green-800",
  N: "bg-red-100 text-red-800",
  Z: "bg-yellow-100 text-yellow-800",
  M: "bg-gray-100 text-gray-600",
  "0": "bg-gray-50 text-gray-400",
};

const ballotLabels: Record<string, string> = {
  A: "Ano",
  N: "Ne",
  Z: "Zdržel se",
  M: "Nepřihlášen",
  "0": "Omluven",
};

export function VoteDetailPage({ voteId }: { voteId: string }) {
  const id = parseInt(voteId, 10);

  const { data, isLoading, isError } = useQuery<VoteDetail>({
    queryKey: ["vote", id],
    queryFn: () =>
      fetch(`/v1/votes/${id}`).then((r) => {
        if (!r.ok) throw new Error("Not found");
        return r.json();
      }),
  });

  if (isLoading) {
    return (
      <div className="space-y-4">
        <div className="h-8 w-64 animate-pulse rounded bg-gray-100" />
        <div className="h-48 animate-pulse rounded-lg bg-gray-100" />
      </div>
    );
  }

  if (isError || !data) {
    return (
      <EmptyState
        title="Hlasování nenalezeno"
        description="Toto hlasování nebylo nalezeno v databázi."
      />
    );
  }

  return (
    <div>
      <Link to="/hlasovani" className="text-sm text-accent hover:underline">
        ← Zpět na hlasování
      </Link>

      <h1 className="mt-3 text-2xl font-bold text-gray-900">{data.title}</h1>
      <p className="mt-1 text-sm text-gray-500">
        Hlasování č. {data.vote_number} · Schůze č. {data.session_number}
        {data.voted_at &&
          ` · ${new Date(data.voted_at).toLocaleDateString("cs-CZ", { day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit" })}`}
      </p>

      {/* Result */}
      <Card className="mt-6">
        <div className="mb-3 flex items-center justify-between">
          <h2 className="text-lg font-semibold">Výsledek</h2>
          <Badge
            variant={data.result_passed ? "green" : "red"}
            className="text-sm"
          >
            {data.result_passed ? "✓ Přijato" : "✗ Zamítnuto"}
          </Badge>
        </div>
        <VoteResultBar
          yes={data.yes_count}
          no={data.no_count}
          abstain={data.abstain_count}
          notLogged={data.not_logged_count}
          excused={data.excused_count}
          passed={data.result_passed}
        />
        <div className="mt-3 flex gap-6 text-xs text-gray-500">
          <span>Přítomno: {data.present_count}</span>
          <span>Potřeba: {data.needed_count}</span>
        </div>
      </Card>

      {/* Party breakdown */}
      {data.party_breakdown && data.party_breakdown.length > 0 && (
        <section className="mt-6">
          <h2 className="mb-3 text-lg font-semibold text-gray-800">
            Rozpad dle stran
          </h2>
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead>
                <tr className="border-b text-left text-xs text-gray-500">
                  <th className="pb-2 font-medium">Strana</th>
                  <th className="pb-2 text-center font-medium">Ano</th>
                  <th className="pb-2 text-center font-medium">Ne</th>
                  <th className="pb-2 text-center font-medium">Zdržel se</th>
                  <th className="pb-2 text-center font-medium">Nepřihl.</th>
                  <th className="pb-2 text-center font-medium">Omluven</th>
                </tr>
              </thead>
              <tbody>
                {data.party_breakdown.map((p) => (
                  <tr key={p.club_name} className="border-b last:border-0">
                    <td className="py-2 font-medium text-gray-800">
                      {p.club_name}
                    </td>
                    <td className="py-2 text-center text-green-700">
                      {p.yes}
                    </td>
                    <td className="py-2 text-center text-red-700">{p.no}</td>
                    <td className="py-2 text-center text-yellow-700">
                      {p.abstain}
                    </td>
                    <td className="py-2 text-center text-gray-500">
                      {p.not_logged}
                    </td>
                    <td className="py-2 text-center text-gray-400">
                      {p.excused}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* Individual ballots */}
      {data.ballots && data.ballots.length > 0 && (
        <section className="mt-6">
          <h2 className="mb-3 text-lg font-semibold text-gray-800">
            Jmenovité hlasování
          </h2>
          <div className="grid gap-1 sm:grid-cols-2 lg:grid-cols-3">
            {data.ballots.map((b) => (
              <Link
                key={b.member_id}
                to="/poslanci/$memberId"
                params={{ memberId: String(b.member_id) }}
                className="flex items-center justify-between rounded border px-3 py-2 text-sm transition-colors hover:bg-gray-50"
              >
                <div className="min-w-0">
                  <span className="text-gray-800">{b.member_name}</span>
                  <span className="ml-1 text-xs text-gray-400">
                    {b.club_name}
                  </span>
                </div>
                <span
                  className={`rounded px-2 py-0.5 text-xs font-medium ${ballotColors[b.ballot_code] ?? "bg-gray-100"}`}
                >
                  {ballotLabels[b.ballot_code] ?? b.ballot_label}
                </span>
              </Link>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
