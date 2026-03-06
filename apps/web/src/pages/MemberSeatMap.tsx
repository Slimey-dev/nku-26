import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  OFFICIAL_GROUP_BY_PERSON_ID,
  OFFICIAL_GROUP_COLORS,
  OFFICIAL_GROUP_LABELS,
  OFFICIAL_SECTIONS,
} from "./memberSeatOfficial";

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

export function MemberSeatMapPage() {
  const [termNumber, setTermNumber] = useState(DEFAULT_TERM);
  const [selectedClub, setSelectedClub] = useState<string>("all");
  const [selectedMemberId, setSelectedMemberId] = useState<number | null>(null);

  const seatQuery = useQuery({
    queryKey: ["member-seat-map", termNumber],
    queryFn: () => fetchSeatMap(termNumber),
  });

  const members = seatQuery.data?.members ?? [];
  const seatedMembers = useMemo(
    () =>
      members
        .filter((member) => member.seat_number != null)
        .sort((a, b) => (a.seat_number ?? 9999) - (b.seat_number ?? 9999)),
    [members],
  );
  const unseatedMembers = useMemo(
    () => members.filter((member) => member.seat_number == null),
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

  const visibleSeats = useMemo(() => {
    if (selectedClub === "all") {
      return seatedMembers;
    }
    return seatedMembers.filter(
      (member) => officialGroupForMember(member) === selectedClub,
    );
  }, [seatedMembers, selectedClub]);

  const chamberPlan = useMemo(
    () => buildChamberPlan(seatedMembers),
    [seatedMembers],
  );
  const selectedMember =
    members.find((member) => member.id === selectedMemberId) ??
    chamberPlan.podium ??
    visibleSeats[0] ??
    null;

  return (
    <div className="seat-page">
      <header className="seat-page-header">
        <h2>Chamber seats</h2>
        <label className="seat-term-input">
          Term
          <input
            type="number"
            min={1}
            value={termNumber}
            onChange={(event) => setTermNumber(Number(event.target.value))}
          />
        </label>
      </header>

      {seatQuery.isLoading && <p className="seat-status">Loading…</p>}
      {seatQuery.isError && (
        <p className="seat-status seat-status--error">
          {seatQuery.error.message}
        </p>
      )}

      {!seatQuery.isLoading && !seatQuery.isError && (
        <>
          <nav className="seat-filters">
            <button
              type="button"
              className={`seat-filter ${selectedClub === "all" ? "is-active" : ""}`}
              onClick={() => setSelectedClub("all")}
            >
              All
            </button>
            {groups.map((group) => (
              <button
                key={group}
                type="button"
                className={`seat-filter ${selectedClub === group ? "is-active" : ""}`}
                onClick={() => setSelectedClub(group)}
              >
                <span
                  className="seat-filter-dot"
                  style={{ backgroundColor: colorForGroup(group, palette) }}
                />
                {OFFICIAL_GROUP_LABELS[group] ?? group}
              </button>
            ))}
          </nav>

          <div className="seat-chamber">
            <div className="psp-seat-map">
              {chamberPlan.sections.map((section) => (
                <div
                  key={section.key}
                  className={`psp-seat-section psp-seat-section-${section.key} ${section.variant === "middle" ? "psp-seat-section-middle" : ""} ${section.variant === "narrow" ? "psp-seat-section-narrow" : ""}`}
                >
                  {section.members.map((member) => (
                    <SeatButton
                      key={member.id}
                      member={member}
                      palette={palette}
                      selectedClub={selectedClub}
                      selected={selectedMemberId === member.id}
                      onSelect={setSelectedMemberId}
                      prominent={section.variant === "podium"}
                    />
                  ))}
                </div>
              ))}
            </div>
          </div>

          <div className="seat-detail-row">
            <div className="seat-detail">
              {selectedMember ? (
                <>
                  <div className="seat-detail-name">
                    {selectedMember.full_name}
                  </div>
                  <div className="seat-detail-meta">
                    Seat {selectedMember.seat_number ?? "–"}
                    {" · "}
                    {OFFICIAL_GROUP_LABELS[
                      officialGroupForMember(selectedMember) ?? ""
                    ] ?? "–"}
                    {" · "}
                    {selectedMember.club_name ?? "–"}
                  </div>
                  <div className="seat-detail-meta">
                    {selectedMember.candidate_party ?? ""}
                    {selectedMember.electoral_region
                      ? ` · ${selectedMember.electoral_region}`
                      : ""}
                  </div>
                  <a
                    href={selectedMember.profile_url}
                    target="_blank"
                    rel="noreferrer"
                    className="seat-detail-link"
                  >
                    PSP profile ↗
                  </a>
                </>
              ) : (
                <span className="seat-detail-meta">
                  Click a seat to see details
                </span>
              )}
            </div>

            <div className="seat-legend">
              {groups.map((group) => (
                <div key={group} className="seat-legend-item">
                  <span
                    className="seat-legend-dot"
                    style={{ backgroundColor: colorForGroup(group, palette) }}
                  />
                  <span>{OFFICIAL_GROUP_LABELS[group] ?? group}</span>
                  <span className="seat-legend-count">
                    {
                      seatedMembers.filter(
                        (m) => officialGroupForMember(m) === group,
                      ).length
                    }
                  </span>
                </div>
              ))}
            </div>
          </div>
        </>
      )}
    </div>
  );
}

function SeatButton({
  member,
  palette,
  selectedClub,
  selected,
  onSelect,
  prominent = false,
}: {
  member: SeatMember;
  palette: Map<string, string>;
  selectedClub: string;
  selected: boolean;
  onSelect: (memberId: number) => void;
  prominent?: boolean;
}) {
  const group = officialGroupForMember(member);
  const dimmed = selectedClub !== "all" && group !== selectedClub;

  return (
    <button
      type="button"
      onClick={() => onSelect(member.id)}
      className={`psp-seat-button ${prominent ? "psp-seat-button-prominent" : ""} ${selected ? "psp-seat-button-selected" : ""} ${dimmed ? "opacity-20" : "opacity-100"}`}
      title={`${member.full_name} • seat ${member.seat_number}`}
    >
      <SeatGlyph color={colorForGroup(group, palette)} prominent={prominent} />
      <span className="sr-only">{member.full_name}</span>
    </button>
  );
}

function SeatGlyph({ color }: { color: string; prominent: boolean }) {
  return (
    <svg
      width={18}
      height={18}
      viewBox="0 0 18 18"
      aria-hidden="true"
      className="block"
    >
      <rect width={18} height={18} rx="2" fill={color} />
    </svg>
  );
}
