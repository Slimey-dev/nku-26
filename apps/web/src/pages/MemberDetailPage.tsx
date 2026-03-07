import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Card } from "../components/Card";
import { Badge } from "../components/Badge";
import { EmptyState } from "../components/EmptyState";

interface Affiliation {
  affiliation_type: string;
  affiliation_name: string;
  valid_from: string | null;
  valid_to: string | null;
}

interface MemberDetail {
  id: number;
  psp_person_id: number;
  full_name: string;
  titles_prefix: string | null;
  titles_suffix: string | null;
  birth_date: string | null;
  electoral_region: string | null;
  candidate_party: string | null;
  profile_url: string;
  affiliations: Affiliation[];
}

function photoUrl(pspId: number) {
  return `https://www.psp.cz/eknih/cdrom/10ps/photos/${pspId}.jpg`;
}

function formatDate(d: string | null) {
  if (!d) return "—";
  return new Date(d).toLocaleDateString("cs-CZ");
}

export function MemberDetailPage({ memberId }: { memberId: string }) {
  const id = parseInt(memberId, 10);

  const { data, isLoading, isError } = useQuery<MemberDetail>({
    queryKey: ["member", id],
    queryFn: () =>
      fetch(`/v1/members/${id}`).then((r) => {
        if (!r.ok) throw new Error("Not found");
        return r.json();
      }),
  });

  if (isLoading) {
    return (
      <div className="space-y-4">
        <div className="h-8 w-48 animate-pulse rounded bg-gray-100" />
        <div className="h-64 animate-pulse rounded-lg bg-gray-100" />
      </div>
    );
  }

  if (isError || !data) {
    return (
      <EmptyState
        title="Poslanec nenalezen"
        description="Tento poslanec nebyl nalezen v databázi."
      />
    );
  }

  const clubs = data.affiliations?.filter(
    (a) => a.affiliation_type === "club",
  );
  const otherAff = data.affiliations?.filter(
    (a) => a.affiliation_type !== "club",
  );

  return (
    <div>
      <Link to="/poslanci" className="text-sm text-accent hover:underline">
        ← Zpět na seznam poslanců
      </Link>

      <div className="mt-4 flex flex-col gap-6 md:flex-row">
        {/* Photo + Basic Info */}
        <div className="flex-shrink-0">
          <img
            src={photoUrl(data.psp_person_id)}
            alt={data.full_name}
            className="h-48 w-48 rounded-lg object-cover bg-gray-100"
            onError={(e) => {
              (e.target as HTMLImageElement).className =
                "h-48 w-48 rounded-lg bg-gray-200";
            }}
          />
        </div>

        <div className="flex-1">
          <h1 className="text-2xl font-bold text-gray-900">
            {data.titles_prefix && (
              <span className="font-normal text-gray-400">
                {data.titles_prefix}{" "}
              </span>
            )}
            {data.full_name}
            {data.titles_suffix && (
              <span className="font-normal text-gray-400">
                , {data.titles_suffix}
              </span>
            )}
          </h1>

          {data.candidate_party && (
            <Badge variant="teal" className="mt-2">
              {data.candidate_party}
            </Badge>
          )}

          <div className="mt-4 grid grid-cols-2 gap-y-2 text-sm">
            {data.electoral_region && (
              <>
                <span className="text-gray-500">Volební kraj</span>
                <span className="text-gray-800">{data.electoral_region}</span>
              </>
            )}
            {data.birth_date && (
              <>
                <span className="text-gray-500">Datum narození</span>
                <span className="text-gray-800">
                  {formatDate(data.birth_date)}
                </span>
              </>
            )}
            <span className="text-gray-500">ID PSP</span>
            <span className="text-gray-800">{data.psp_person_id}</span>
          </div>

          <a
            href={data.profile_url}
            target="_blank"
            rel="noopener noreferrer"
            className="mt-3 inline-block text-sm text-accent hover:underline"
          >
            Profil na psp.cz →
          </a>
        </div>
      </div>

      {/* Affiliations */}
      {clubs && clubs.length > 0 && (
        <section className="mt-8">
          <h2 className="mb-3 text-lg font-semibold text-gray-800">
            Poslanecké kluby
          </h2>
          <div className="space-y-2">
            {clubs.map((a, i) => (
              <Card key={i} className="flex items-center justify-between py-3">
                <span className="font-medium text-gray-800">
                  {a.affiliation_name}
                </span>
                <span className="text-xs text-gray-400">
                  {formatDate(a.valid_from)}
                  {a.valid_to ? ` — ${formatDate(a.valid_to)}` : " — dosud"}
                </span>
              </Card>
            ))}
          </div>
        </section>
      )}

      {otherAff && otherAff.length > 0 && (
        <section className="mt-6">
          <h2 className="mb-3 text-lg font-semibold text-gray-800">
            Další členství
          </h2>
          <div className="space-y-2">
            {otherAff.map((a, i) => (
              <Card key={i} className="flex items-center justify-between py-3">
                <div>
                  <span className="font-medium text-gray-800">
                    {a.affiliation_name}
                  </span>
                  <span className="ml-2 text-xs text-gray-400">
                    ({a.affiliation_type})
                  </span>
                </div>
                <span className="text-xs text-gray-400">
                  {formatDate(a.valid_from)}
                  {a.valid_to ? ` — ${formatDate(a.valid_to)}` : " — dosud"}
                </span>
              </Card>
            ))}
          </div>
        </section>
      )}

      {(!data.affiliations || data.affiliations.length === 0) && (
        <section className="mt-8">
          <EmptyState
            title="Žádná členství"
            description="Pro tohoto poslance zatím nejsou k dispozici data o členství."
          />
        </section>
      )}
    </div>
  );
}
