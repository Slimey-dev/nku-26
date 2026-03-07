import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Card } from "../components/Card";
import { Badge } from "../components/Badge";
import { Pagination } from "../components/Pagination";
import { EmptyState } from "../components/EmptyState";

interface MemberItem {
  id: number;
  psp_person_id: number;
  full_name: string;
  titles_prefix: string | null;
  titles_suffix: string | null;
  electoral_region: string | null;
  candidate_party: string | null;
  profile_url: string;
}

const LIMIT = 50;

/** Derive the PSP photo URL from psp_person_id */
function photoUrl(pspId: number) {
  return `https://www.psp.cz/eknih/cdrom/10ps/photos/${pspId}.jpg`;
}

export function MemberListPage() {
  const [offset, setOffset] = useState(0);
  const [partyFilter, setPartyFilter] = useState<string | null>(null);

  const { data, isLoading } = useQuery<{ members: MemberItem[] }>({
    queryKey: ["members", offset, partyFilter],
    queryFn: () => {
      const params = new URLSearchParams({
        limit: String(LIMIT),
        offset: String(offset),
      });
      if (partyFilter) params.set("party", partyFilter);
      return fetch(`/v1/members?${params}`).then((r) => r.json());
    },
  });

  // Collect unique parties for filter (from current page)
  const parties = data?.members
    ? [...new Set(data.members.map((m) => m.candidate_party).filter(Boolean))]
        .sort()
    : [];

  return (
    <div>
      <h1 className="mb-2 text-2xl font-bold text-gray-900">Poslanci</h1>
      <p className="mb-6 text-sm text-gray-500">
        Přehled poslanců Poslanecké sněmovny ČR
      </p>

      {/* Party filter */}
      {parties.length > 0 && (
        <div className="mb-6 flex flex-wrap gap-2">
          <button
            onClick={() => {
              setPartyFilter(null);
              setOffset(0);
            }}
            className={
              partyFilter === null
                ? "rounded-full bg-accent px-3 py-1 text-xs font-medium text-white"
                : "rounded-full border border-gray-300 px-3 py-1 text-xs text-gray-600 hover:bg-gray-50"
            }
          >
            Všichni
          </button>
          {parties.map((p) => (
            <button
              key={p}
              onClick={() => {
                setPartyFilter(p!);
                setOffset(0);
              }}
              className={
                partyFilter === p
                  ? "rounded-full bg-accent px-3 py-1 text-xs font-medium text-white"
                  : "rounded-full border border-gray-300 px-3 py-1 text-xs text-gray-600 hover:bg-gray-50"
              }
            >
              {p}
            </button>
          ))}
        </div>
      )}

      {isLoading && (
        <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
          {[1, 2, 3, 4, 5, 6, 7, 8].map((i) => (
            <div
              key={i}
              className="h-40 animate-pulse rounded-lg bg-gray-100"
            />
          ))}
        </div>
      )}

      {!isLoading && (!data?.members || data.members.length === 0) && (
        <EmptyState
          title="Žádní poslanci"
          description="Data poslanců zatím nebyla naingestována."
        />
      )}

      <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-3 lg:grid-cols-4">
        {data?.members?.map((m) => (
          <Link
            key={m.id}
            to="/poslanci/$memberId"
            params={{ memberId: String(m.id) }}
            className="group"
          >
            <Card className="text-center transition-shadow group-hover:shadow-md">
              <img
                src={photoUrl(m.psp_person_id)}
                alt={m.full_name}
                className="mx-auto mb-3 h-20 w-20 rounded-full object-cover bg-gray-100"
                loading="lazy"
                onError={(e) => {
                  (e.target as HTMLImageElement).src = "";
                  (e.target as HTMLImageElement).className =
                    "mx-auto mb-3 h-20 w-20 rounded-full bg-gray-200";
                }}
              />
              <h3 className="text-sm font-semibold text-gray-800">
                {m.titles_prefix && (
                  <span className="font-normal text-gray-400">
                    {m.titles_prefix}{" "}
                  </span>
                )}
                {m.full_name}
                {m.titles_suffix && (
                  <span className="font-normal text-gray-400">
                    , {m.titles_suffix}
                  </span>
                )}
              </h3>
              {m.candidate_party && (
                <Badge variant="teal" className="mt-2">
                  {m.candidate_party}
                </Badge>
              )}
              {m.electoral_region && (
                <p className="mt-1 text-xs text-gray-400">
                  {m.electoral_region}
                </p>
              )}
            </Card>
          </Link>
        ))}
      </div>

      {data?.members && data.members.length > 0 && (
        <Pagination offset={offset} limit={LIMIT} onChange={setOffset} />
      )}
    </div>
  );
}
