import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  OFFICIAL_GROUP_BY_PERSON_ID,
  OFFICIAL_GROUP_COLORS,
  OFFICIAL_GROUP_LABELS,
  OFFICIAL_SECTIONS,
} from "../memberSeatOfficial";

type SeatMember = {
  id: number;
  psp_person_id: number;
  full_name: string;
  electoral_region?: string | null;
  candidate_party?: string | null;
  club_name?: string | null;
  seat_number?: number | null;
  profile_url: string;
};

type SeatMapResponse = {
  term_number: number;
  members: SeatMember[];
};

const DEFAULT_TERM = 10;
const FALLBACK_COLORS = Object.values(OFFICIAL_GROUP_COLORS);

async function fetchSeatMap(termNumber: number): Promise<SeatMapResponse> {
  const res = await fetch(`/v1/members/seats?term_number=${termNumber}`);
  if (!res.ok) {
    throw new Error(`HTTP ${res.status}`);
  }
  return res.json();
}

function officialGroupForMember(member: SeatMember) {
  return OFFICIAL_GROUP_BY_PERSON_ID[member.psp_person_id] ?? null;
}

function colorForGroup(
  group: string | null | undefined,
  palette: Map<string, string>,
) {
  if (!group) {
    return "#9aa7b6";
  }
  return palette.get(group) ?? OFFICIAL_GROUP_COLORS[group] ?? "#64748b";
}

function buildChamberPlan(members: SeatMember[]) {
  const byPersonId = new Map<number, SeatMember>();
  members.forEach((member) => {
    byPersonId.set(member.psp_person_id, member);
  });

  const usedIds = new Set<number>();
  const sections = OFFICIAL_SECTIONS.map((section) => {
    const sectionMembers = section.ids
      .map((personId) => byPersonId.get(personId))
      .filter((member): member is SeatMember => Boolean(member));
    sectionMembers.forEach((member) => usedIds.add(member.psp_person_id));
    return { ...section, members: sectionMembers };
  });

  const podium =
    sections.find((section) => section.key === "0")?.members[0] ?? null;

  return {
    podium,
    sections,
    overflow: members.filter((member) => !usedIds.has(member.psp_person_id)),
  };
}

export function SeatingPage() {
  const [selectedClub, setSelectedClub] = useState<string>("all");
  const [selectedMemberId, setSelectedMemberId] = useState<number | null>(null);

  // Tooltip state
  const [hoveredMember, setHoveredMember] = useState<SeatMember | null>(null);
  const [tooltipPos, setTooltipPos] = useState({ x: 0, y: 0 });

  const seatQuery = useQuery({
    queryKey: ["member-seat-map", DEFAULT_TERM],
    queryFn: () => fetchSeatMap(DEFAULT_TERM),
  });

  const members = seatQuery.data?.members ?? [];
  const seatedMembers = useMemo(
    () =>
      members
        .filter((member) => member.seat_number != null)
        .sort((a, b) => (a.seat_number ?? 9999) - (b.seat_number ?? 9999)),
    [members],
  );

  const groups = useMemo(() => {
    const labels = Array.from(
      new Set(
        seatedMembers
          .map((member) => officialGroupForMember(member))
          .filter(Boolean),
      ),
    ) as string[];
    return labels.sort((a, b) =>
      (OFFICIAL_GROUP_LABELS[a] ?? a).localeCompare(
        OFFICIAL_GROUP_LABELS[b] ?? b,
        "cs",
      ),
    );
  }, [seatedMembers]);

  const palette = useMemo(() => {
    const map = new Map<string, string>();
    groups.forEach((group, index) => {
      map.set(
        group,
        OFFICIAL_GROUP_COLORS[group] ??
          FALLBACK_COLORS[index % FALLBACK_COLORS.length],
      );
    });
    return map;
  }, [groups]);

  const chamberPlan = useMemo(
    () => buildChamberPlan(seatedMembers),
    [seatedMembers],
  );

  const selectedMember =
    members.find((member) => member.id === selectedMemberId) ?? null;

  return (
    <div className="flex flex-col items-center">
      <section className="w-full bg-skin px-4 py-12 md:py-20">
        <div className="container mx-auto max-w-4xl text-center">
          <h1 className="font-serif text-4xl font-bold leading-tight text-text-primary md:text-5xl">
            Zasedací pořádek
          </h1>
          <p className="mx-auto mt-4 max-w-2xl text-lg font-medium text-text-muted">
            Rozmístění poslanců v jednacím sále Poslanecké sněmovny
          </p>
        </div>
      </section>

      <section className="w-full bg-skin-light px-4 py-12">
        <div className="container mx-auto max-w-5xl flex flex-col gap-8">
          {seatQuery.isLoading && (
            <div className="text-center text-text-muted animate-pulse">
              Načítání zasedacího pořádku...
            </div>
          )}

          {seatQuery.isError && (
            <div className="text-center text-red-600">
              Nastala chyba při načítání dat.
            </div>
          )}

          {!seatQuery.isLoading && !seatQuery.isError && (
            <>
              {/* Filters */}
              <div className="flex flex-wrap justify-center gap-2 md:gap-3">
                <button
                  type="button"
                  className={`inline-flex items-center gap-2 rounded-full border px-4 py-1.5 text-sm font-medium transition-colors ${
                    selectedClub === "all"
                      ? "border-accent bg-accent text-skin-light shadow-sm"
                      : "border-skin-dark bg-skin text-text-primary hover:bg-skin-dark/20"
                  }`}
                  onClick={() => setSelectedClub("all")}
                >
                  Všechny kluby
                </button>
                {groups.map((group) => (
                  <button
                    key={group}
                    type="button"
                    className={`inline-flex items-center gap-2 rounded-full border px-4 py-1.5 text-sm font-medium transition-colors ${
                      selectedClub === group
                        ? "border-accent bg-accent text-skin-light shadow-sm"
                        : "border-skin-dark bg-skin text-text-primary hover:bg-skin-dark/20"
                    }`}
                    onClick={() => setSelectedClub(group)}
                  >
                    <span
                      className="h-3 w-3 rounded-full"
                      style={{ backgroundColor: colorForGroup(group, palette) }}
                    />
                    {OFFICIAL_GROUP_LABELS[group] ?? group}
                  </button>
                ))}
              </div>

              {/* Chamber Map */}
              <div className="relative mx-auto w-full max-w-3xl rounded-sm border border-skin-dark bg-skin p-6 shadow-sm overflow-x-auto">
                <div className="min-w-[620px] py-4">
                  <div className="psp-seat-map mx-auto relative">
                    {chamberPlan.sections.map((section) => (
                      <div
                        key={section.key}
                        className={`psp-seat-section psp-seat-section-${section.key} ${
                          section.variant === "middle"
                            ? "psp-seat-section-middle"
                            : ""
                        } ${section.variant === "narrow" ? "psp-seat-section-narrow" : ""}`}
                      >
                        {section.members.map((member) => {
                          const group = officialGroupForMember(member);
                          const isDimmed =
                            selectedClub !== "all" && group !== selectedClub;

                          return (
                            <button
                              key={member.id}
                              type="button"
                              onClick={() => setSelectedMemberId(member.id)}
                              onMouseEnter={(e) => {
                                const rect =
                                  e.currentTarget.getBoundingClientRect();
                                setTooltipPos({
                                  x: rect.left + rect.width / 2,
                                  y: rect.top - 8,
                                });
                                setHoveredMember(member);
                              }}
                              onMouseLeave={() => setHoveredMember(null)}
                              className={`flex h-[18px] w-[18px] items-center justify-center border-0 bg-transparent p-0 transition-all hover:brightness-110 focus:outline-none focus:ring-2 focus:ring-accent ${
                                section.variant === "podium"
                                  ? "h-[20px] w-[20px]"
                                  : ""
                              } ${selectedMemberId === member.id ? "ring-2 ring-accent ring-offset-2 ring-offset-skin" : ""} ${
                                isDimmed ? "opacity-20" : "opacity-100"
                              }`}
                              aria-label={`${member.full_name} - Sedadlo ${member.seat_number}`}
                            >
                              <SeatGlyph
                                color={colorForGroup(group, palette)}
                                prominent={section.variant === "podium"}
                              />
                            </button>
                          );
                        })}
                      </div>
                    ))}
                  </div>
                </div>
              </div>

              {/* Legend & Details split */}
              <div className="mx-auto w-full max-w-3xl grid grid-cols-1 md:grid-cols-2 gap-6">
                {/* Details Card */}
                <div className="rounded-sm border border-skin-dark bg-skin p-6 shadow-sm min-h-[160px] flex flex-col justify-center">
                  {selectedMember ? (
                    <div className="flex gap-4">
                      <div className="shrink-0 pt-0.5">
                        <img
                          src={`https://www.psp.cz/eknih/cdrom/2025ps/eknih/2025ps/poslanci/i${selectedMember.psp_person_id}.jpg`}
                          alt={selectedMember.full_name}
                          className="w-20 h-[106px] object-cover rounded-sm shadow-sm border border-skin-dark"
                          onError={(e) => {
                            e.currentTarget.style.display = "none";
                          }}
                        />
                      </div>
                      <div className="flex-1 min-w-0">
                        <h3 className="font-serif text-xl font-bold text-text-primary mb-1 mt-0 leading-tight">
                          {selectedMember.full_name}
                        </h3>
                        <div className="flex flex-col gap-1 text-sm text-text-muted mt-2">
                          <p>
                            <span className="font-medium text-text-primary">
                              Klub:
                            </span>{" "}
                            {OFFICIAL_GROUP_LABELS[
                              officialGroupForMember(selectedMember) ?? ""
                            ] ?? "Nezařazený"}
                          </p>
                          <p>
                            <span className="font-medium text-text-primary">
                              Strana a region:
                            </span>{" "}
                            {selectedMember.candidate_party ?? "N/A"}{" "}
                            {selectedMember.electoral_region
                              ? `(${selectedMember.electoral_region})`
                              : ""}
                          </p>
                          <p>
                            <span className="font-medium text-text-primary">
                              Sedadlo:
                            </span>{" "}
                            č. {selectedMember.seat_number ?? "N/A"}
                          </p>
                          <a
                            href={selectedMember.profile_url}
                            target="_blank"
                            rel="noreferrer"
                            className="inline-flex items-center text-accent hover:text-accent-dark font-medium transition-colors w-fit"
                          >
                            Profil na PSP.cz
                            <svg
                              className="ml-1 h-3 w-3"
                              fill="none"
                              viewBox="0 0 24 24"
                              stroke="currentColor"
                            >
                              <path
                                strokeLinecap="round"
                                strokeLinejoin="round"
                                strokeWidth={2}
                                d="M10 6H6a2 2 0 00-2 2v10a2 2 0 002 2h10a2 2 0 002-2v-4M14 4h6m0 0v6m0-6L10 14"
                              />
                            </svg>
                          </a>
                        </div>
                      </div>
                    </div>
                  ) : (
                    <div className="text-center text-text-muted">
                      <svg
                        className="mx-auto h-8 w-8 mb-2 opacity-50"
                        fill="none"
                        viewBox="0 0 24 24"
                        stroke="currentColor"
                      >
                        <path
                          strokeLinecap="round"
                          strokeLinejoin="round"
                          strokeWidth={1.5}
                          d="M15 15l-2 5L9 9l11 4-5 2zm0 0l5 5M7.188 2.239l.777 2.897M5.136 7.965l-2.898-.777M13.95 4.05l-2.122 2.122m-5.657 5.656l-2.12 2.122"
                        />
                      </svg>
                      Vyberte poslance kliknutím na místo v sále.
                    </div>
                  )}
                </div>

                {/* Legend */}
                <div className="rounded-sm border border-skin-dark bg-skin p-6 shadow-sm">
                  <h4 className="text-sm font-semibold text-text-primary mb-3 uppercase tracking-wider">
                    Poslanecké kluby
                  </h4>
                  <div className="flex flex-col gap-2">
                    {groups.map((group) => {
                      const count = seatedMembers.filter(
                        (m) => officialGroupForMember(m) === group,
                      ).length;
                      return (
                        <div
                          key={group}
                          className="flex items-center justify-between"
                        >
                          <div className="flex items-center gap-2">
                            <span
                              className="h-3 w-3 rounded-full"
                              style={{
                                backgroundColor: colorForGroup(group, palette),
                              }}
                            />
                            <span className="text-sm text-text-primary">
                              {OFFICIAL_GROUP_LABELS[group] ?? group}
                            </span>
                          </div>
                          <span className="text-xs font-medium text-text-muted bg-skin-dark/20 px-2 py-0.5 rounded-full">
                            {count}
                          </span>
                        </div>
                      );
                    })}
                  </div>
                </div>
              </div>
            </>
          )}
        </div>
      </section>

      {/* Floating Tooltip */}
      {hoveredMember && (
        <div
          className="pointer-events-none fixed z-50 -translate-x-1/2 -translate-y-full px-3 py-2 text-sm bg-text-primary text-skin-light rounded-sm shadow-lg whitespace-nowrap"
          style={{
            left: tooltipPos.x,
            top: tooltipPos.y,
          }}
        >
          <div className="font-semibold">{hoveredMember.full_name}</div>
          <div className="text-xs opacity-90">
            {OFFICIAL_GROUP_LABELS[
              officialGroupForMember(hoveredMember) ?? ""
            ] ??
              hoveredMember.club_name ??
              "Nezařazený"}{" "}
            • Sedadlo {hoveredMember.seat_number}
          </div>
          {/* Tooltip caret */}
          <div className="absolute left-1/2 bottom-0 -mb-1 -ml-1 h-2 w-2 rotate-45 bg-text-primary" />
        </div>
      )}
    </div>
  );
}

function SeatGlyph({
  color,
  prominent,
}: {
  color: string;
  prominent: boolean;
}) {
  const size = prominent ? 20 : 18;
  return (
    <svg
      width={size}
      height={size}
      viewBox={`0 0 ${size} ${size}`}
      aria-hidden="true"
      className="block"
    >
      <rect width={size} height={size} rx="2" fill={color} />
    </svg>
  );
}
