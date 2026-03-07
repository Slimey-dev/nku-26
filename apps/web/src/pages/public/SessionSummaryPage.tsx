import { useState, useMemo, useRef, useCallback } from "react";
import { createPortal } from "react-dom";
import { useQuery } from "@tanstack/react-query";
import { useParams, Link } from "@tanstack/react-router";
import Markdown from "react-markdown";
import rehypeRaw from "rehype-raw";
import remarkGfm from "remark-gfm";

import {
  OFFICIAL_GROUP_BY_PERSON_ID,
  OFFICIAL_GROUP_COLORS,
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

function normalizeName(fullName: string) {
  const titles = [
    "prof.",
    "doc.",
    "ing.",
    "mgr.",
    "bc.",
    "phdr.",
    "judr.",
    "mudr.",
    "rndr.",
    "ph.d.",
    "csc.",
    "drsc.",
    "mba",
    "mpa",
    "mha",
    "ll.m.",
    "dba",
    "bca.",
    "mga.",
    "thlic.",
    "thdr.",
    "mdr.",
    "ll.m",
    "cba",
  ];
  let parts = fullName.split(/[\s,]+/);
  parts = parts.filter((p) => !titles.includes(p.toLowerCase()));
  return parts.join(" ");
}

function extractText(node: any): string {
  if (typeof node === "string") return node;
  if (typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(extractText).join("");
  if (node && node.props && node.props.children)
    return extractText(node.props.children);
  return "";
}

function MemberTooltipWrapper({
  member,
  children,
  as: Tag = "strong",
}: {
  member: SeatMember;
  children: React.ReactNode;
  as?: "strong" | "h3";
}) {
  const [show, setShow] = useState(false);
  const [pos, setPos] = useState({ x: 0, y: 0 });
  const [imgError, setImgError] = useState(false);
  const hideTimeout = useRef<number | null>(null);
  const triggerRef = useRef<HTMLElement | null>(null);

  const updatePos = useCallback(() => {
    if (!triggerRef.current) return;
    const rect = triggerRef.current.getBoundingClientRect();
    setPos({ x: rect.left + rect.width / 2, y: rect.top });
  }, []);

  const handleMouseEnter = useCallback(() => {
    if (hideTimeout.current) clearTimeout(hideTimeout.current);
    updatePos();
    setShow(true);
  }, [updatePos]);

  const handleMouseLeave = useCallback(() => {
    hideTimeout.current = window.setTimeout(() => setShow(false), 150);
  }, []);

  const tooltipMouseEnter = useCallback(() => {
    if (hideTimeout.current) clearTimeout(hideTimeout.current);
  }, []);

  const officialGroupId = OFFICIAL_GROUP_BY_PERSON_ID[member.psp_person_id];
  const clubColor = officialGroupId
    ? OFFICIAL_GROUP_COLORS[officialGroupId]
    : "#9CA3AF";

  return (
    <>
      <Tag
        ref={triggerRef}
        onMouseEnter={handleMouseEnter}
        onMouseLeave={handleMouseLeave}
        className={
          Tag === "strong"
            ? "font-semibold text-text-primary underline decoration-dotted decoration-text-muted hover:decoration-accent cursor-help underline-offset-4"
            : "font-serif text-xl font-bold text-text-primary mt-8 mb-3 underline decoration-dotted decoration-text-muted hover:decoration-accent cursor-help underline-offset-4 inline-block w-fit"
        }
      >
        {children}
      </Tag>
      {show &&
        createPortal(
          <div
            onMouseEnter={tooltipMouseEnter}
            onMouseLeave={handleMouseLeave}
            className="fixed z-[9999] flex items-center gap-4 w-72 p-4 bg-skin-light border border-skin-dark rounded-md shadow-xl pointer-events-auto"
            style={{
              top: pos.y - 8,
              left: pos.x,
              transform: "translate(-50%, -100%)",
            }}
          >
            {!imgError ? (
              <img
                src={`https://www.psp.cz/eknih/cdrom/2025ps/eknih/2025ps/poslanci/i${member.psp_person_id}.jpg`}
                alt={member.full_name}
                className="w-16 h-16 object-cover rounded-full border border-skin-dark/20 shadow-sm shrink-0"
                onError={() => setImgError(true)}
              />
            ) : (
              <div className="w-16 h-16 rounded-full bg-skin border border-skin-dark/20 flex items-center justify-center text-text-muted shrink-0">
                <svg
                  className="w-8 h-8"
                  fill="none"
                  viewBox="0 0 24 24"
                  stroke="currentColor"
                >
                  <path
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    strokeWidth={1}
                    d="M16 7a4 4 0 11-8 0 4 4 0 018 0zM12 14a7 7 0 00-7 7h14a7 7 0 00-7-7z"
                  />
                </svg>
              </div>
            )}
            <div className="flex flex-col text-left">
              <div className="font-bold text-base text-text-primary leading-tight">
                {member.full_name}
              </div>
              <div className="flex items-center gap-1.5 mt-1.5">
                <span
                  className="w-2.5 h-2.5 rounded-full shrink-0"
                  style={{ backgroundColor: clubColor }}
                />
                <span className="text-xs font-medium text-text-muted leading-tight">
                  {member.club_name || "Bez klubu"}
                </span>
              </div>
              {member.electoral_region && (
                <div className="text-[11px] text-text-muted mt-1 leading-tight">
                  {member.electoral_region}
                </div>
              )}
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}

interface SummarySourceItem {
  source_type: string;
  source_id: number;
  source_context?: Record<string, unknown> | null;
}

interface SummaryResult {
  session_number: number;
  type: string;
  language: string;
  version: number;
  content_markdown: string;
  sources?: SummarySourceItem[] | null;
}

interface TranscriptUtterance {
  id: number;
  utterance_seq: number;
  day_order: number;
  text: string;
  source_speech_url: string;
  started_at?: string | null;
  speaker_label?: string | null;
  speaker_role?: string | null;
  member_name?: string | null;
  member_party?: string | null;
  agenda_title?: string | null;
}

interface TranscriptResponse {
  term_number: number;
  session_number: number;
  utterance_count: number;
  day_count: number;
  utterances: TranscriptUtterance[];
}

function TranscriptModal({
  utteranceId,
  transcript,
  onClose,
}: {
  utteranceId: number;
  transcript: TranscriptResponse | null;
  onClose: () => void;
}) {
  if (!transcript) return null;
  const utterance = transcript.utterances.find((u) => u.id === utteranceId);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/40 backdrop-blur-sm p-4"
      onClick={onClose}
    >
      <div
        className="relative w-full max-w-2xl bg-skin-light rounded-sm border border-skin-dark p-6 shadow-xl flex flex-col max-h-[80vh]"
        onClick={(e) => e.stopPropagation()}
      >
        <button
          onClick={onClose}
          className="absolute top-4 right-4 text-text-muted hover:text-text-primary transition-colors"
        >
          <svg
            className="w-6 h-6"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={2}
              d="M6 18L18 6M6 6l12 12"
            />
          </svg>
        </button>
        <h3 className="font-serif text-2xl font-bold text-text-primary mb-4 pr-8">
          {utterance?.speaker_label || "Přepis vystoupení"}
        </h3>
        <div className="overflow-y-auto flex-1 pr-2 prose items-baseline text-text-primary text-lg">
          <div className="bg-skin p-4 rounded-sm border border-skin-dark/50">
            {utterance ? (
              <p className="leading-relaxed whitespace-pre-wrap">
                {utterance.text}
              </p>
            ) : (
              <p className="italic">Nenalezeno...</p>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

export function SessionSummaryPage() {
  const { id } = useParams({ strict: false });
  const [modalUtteranceId, setModalUtteranceId] = useState<number | null>(null);

  const { data: summary, isLoading: isSummaryLoading } =
    useQuery<SummaryResult>({
      queryKey: ["summary", id],
      queryFn: async () => {
        const res = await fetch(`/v1/sessions/${id}/summary?type=session`);
        if (!res.ok) throw new Error("Failed to fetch summary");
        return res.json();
      },
    });

  const { data: transcript, isLoading: isTranscriptLoading } =
    useQuery<TranscriptResponse>({
      queryKey: ["transcript", id],
      queryFn: async () => {
        const res = await fetch(`/v1/sessions/${id}/utterances`);
        if (!res.ok) throw new Error("Failed to fetch transcript");
        return res.json();
      },
    });

  const seatQuery = useQuery({
    queryKey: ["member-seat-map", 10],
    queryFn: async () => {
      const res = await fetch(`/v1/members/seats?term_number=10`);
      if (!res.ok) throw new Error("Failed to load seat map");
      return res.json() as Promise<SeatMapResponse>;
    },
  });

  const membersMap = useMemo(() => {
    const map = new Map<string, SeatMember | null>();
    const members = seatQuery.data?.members || [];
    for (const m of members) {
      const normalized = normalizeName(m.full_name);
      const key = normalized.toLowerCase();

      if (map.has(key)) {
        map.set(key, null); // Ambiguous name
      } else {
        map.set(key, m);
      }

      const parts = normalized.split(" ");
      if (parts.length > 1) {
        const lastName = parts[parts.length - 1].toLowerCase();
        if (map.has(lastName)) {
          map.set(lastName, null); // Ambiguous surname
        } else {
          map.set(lastName, m);
        }
      }
    }
    return map;
  }, [seatQuery.data]);

  const webSources = useMemo(() => {
    return (summary?.sources ?? []).filter((s) => s.source_type === "web");
  }, [summary]);

  const processedMarkdown = useMemo(() => {
    if (!summary) return "";
    const stripped = summary.content_markdown.replace(
      /\n+(?:---\s*\n+)?(?:\*{1,2}|#{1,4}\s*)?(?:Zdroje|Sources|References)\s*:?\s*(?:\*{1,2})?\s*\n[\s\S]*$/i,
      "",
    );
    return stripped
      .replace(/\[U(\d+(?:,\s*U\d+)*)\]/g, (_match, inner: string) =>
        inner
          .split(/,\s*/)
          .map((tok) => {
            const numId = tok.replace(/^U/, "");
            return `<uref data-id="${numId}"></uref>`;
          })
          .join(" "),
      )
      .replace(/\[(\d+)\](?!\()/g, '<wref data-id="$1"></wref>');
  }, [summary]);

  const markdownComponents = useMemo(
    () => ({
      uref: (props: any) => {
        const uid = Number(props["data-id"]);
        if (!uid) return null;
        return (
          <button
            onClick={() => setModalUtteranceId(uid)}
            className="mx-0.5 inline-flex items-center rounded-sm bg-accent/10 px-1 py-0 text-xs font-semibold text-accent transition-colors hover:bg-accent hover:text-skin-light cursor-pointer border border-accent/20 align-text-bottom"
            title={`View utterance ${uid}`}
          >
            U{uid}
          </button>
        );
      },
      wref: (props: any) => {
        const uid = Number(props["data-id"]);
        if (!uid) return null;
        return (
          <button
            onClick={() => {
              const el = document.getElementById(`web-source-${uid}`);
              if (el)
                el.scrollIntoView({ behavior: "smooth", block: "center" });
            }}
            className="mx-0.5 inline-flex items-center justify-center rounded-full bg-accent/10 w-4 h-4 text-[10px] font-bold text-accent align-text-bottom border border-accent/20 cursor-pointer transition-colors hover:bg-accent hover:text-skin-light"
          >
            {uid}
          </button>
        );
      },
      h1: ({ children }: any) => (
        <h1 className="font-serif text-3xl md:text-4xl font-bold text-text-primary mt-12 mb-6">
          {children}
        </h1>
      ),
      h2: ({ children }: any) => (
        <h2 className="font-serif text-2xl font-bold text-text-primary mt-10 mb-4 pb-2 border-b border-skin-dark">
          {children}
        </h2>
      ),
      h3: ({ children }: any) => {
        const text = extractText(children).trim();
        const m = membersMap.get(text.toLowerCase());
        if (m) {
          return (
            <MemberTooltipWrapper member={m} as="h3">
              {children}
            </MemberTooltipWrapper>
          );
        }
        return (
          <h3 className="font-serif text-xl font-bold text-text-primary mt-8 mb-3">
            {children}
          </h3>
        );
      },
      p: ({ children }: any) => (
        <p className="text-lg leading-relaxed text-text-primary mb-6">
          {children}
        </p>
      ),
      strong: ({ children }: any) => {
        const text = extractText(children).trim();
        const m = membersMap.get(text.toLowerCase());
        if (m) {
          return (
            <MemberTooltipWrapper member={m} as="strong">
              {children}
            </MemberTooltipWrapper>
          );
        }
        return (
          <strong className="font-semibold text-text-primary">
            {children}
          </strong>
        );
      },
      ul: ({ children }: any) => (
        <ul className="space-y-2 mb-6 ml-6 text-lg text-text-primary list-disc marker:text-accent">
          {children}
        </ul>
      ),
      ol: ({ children }: any) => (
        <ol className="space-y-2 mb-6 ml-6 text-lg list-decimal text-text-primary marker:text-accent font-semibold">
          {children}
        </ol>
      ),
      li: ({ children }: any) => (
        <li className="leading-relaxed pl-2 font-normal text-text-primary">
          {children}
        </li>
      ),
      a: ({ href, children }: any) => (
        <a
          href={href}
          target="_blank"
          rel="noreferrer"
          className="text-accent underline decoration-accent/30 underline-offset-4 hover:decoration-accent transition-all"
        >
          {children}
        </a>
      ),
      blockquote: ({ children }: any) => (
        <blockquote className="border-l-4 border-accent pl-6 my-6 text-xl font-serif italic leading-relaxed text-text-primary">
          {children}
        </blockquote>
      ),
      table: ({ children }: any) => (
        <div className="my-8 overflow-x-auto rounded-sm border border-skin-dark w-full">
          <table className="min-w-full text-left text-lg text-text-primary divide-y divide-skin-dark">
            {children}
          </table>
        </div>
      ),
      thead: ({ children }: any) => (
        <thead className="bg-skin">{children}</thead>
      ),
      th: ({ children }: any) => (
        <th className="px-4 py-3 font-semibold text-text-primary">
          {children}
        </th>
      ),
      td: ({ children }: any) => (
        <td className="px-4 py-3 border-t border-skin-dark whitespace-nowrap">
          {children}
        </td>
      ),
      hr: () => <hr className="my-10 border-skin-dark" />,
      details: ({ children }: any) => (
        <details className="group my-4 overflow-hidden rounded-md border border-skin-dark bg-skin transition-colors duration-300 open:bg-skin-light">
          {children}
        </details>
      ),
      summary: ({ children }: any) => (
        <summary className="cursor-pointer px-5 py-4 font-serif text-lg font-semibold text-text-primary hover:bg-black/5 transition-colors flex items-center select-none list-none marker:hidden">
          <svg
            className="mr-3 h-4 w-4 text-accent transition-transform duration-300 group-open:rotate-90 flex-shrink-0"
            fill="none"
            viewBox="0 0 24 24"
            stroke="currentColor"
          >
            <path
              strokeLinecap="round"
              strokeLinejoin="round"
              strokeWidth={3}
              d="M9 5l7 7-7 7"
            />
          </svg>
          {children}
        </summary>
      ),
    }),
    [membersMap],
  );

  return (
    <div className="flex flex-col items-center min-h-screen bg-skin-light">
      <header className="w-full bg-skin px-4 py-16 md:py-24 border-b border-skin-dark">
        <div className="container mx-auto max-w-4xl">
          <Link
            to="/"
            className="inline-flex items-center text-sm font-semibold uppercase tracking-wider text-text-muted hover:text-accent transition-colors mb-8"
          >
            &larr; Zpět na úvod
          </Link>
          <h1 className="font-serif text-4xl md:text-6xl font-bold leading-tight text-text-primary">
            Shrnutí dění ve Sněmovně
          </h1>
          <div className="mt-6 inline-flex items-center rounded-full border border-skin-dark bg-skin-light px-4 py-1.5 text-sm font-semibold uppercase tracking-wider text-accent shadow-sm">
            Schůze č. {id}
          </div>
        </div>
      </header>

      <main className="w-full px-4 py-12 md:py-20">
        <article className="container mx-auto max-w-4xl bg-skin-light">
          {isSummaryLoading ? (
            <div className="text-center text-text-muted text-lg py-20">
              Načítám shrnutí...
            </div>
          ) : !summary ? (
            <div className="text-center text-text-muted text-lg py-20">
              Shrnutí pro tuto schůzi nebylo nalezeno.
            </div>
          ) : (
            <div className="markdown-body">
              <Markdown
                rehypePlugins={[rehypeRaw]}
                remarkPlugins={[remarkGfm]}
                components={markdownComponents}
              >
                {processedMarkdown}
              </Markdown>

              {webSources.length > 0 && (
                <div className="mt-16 pt-10 border-t border-skin-dark">
                  <h2 className="font-serif text-2xl font-bold text-text-primary mb-6">
                    Použité webové zdroje
                  </h2>
                  <ul className="space-y-4 list-none pl-0">
                    {webSources.map((source, index) => {
                      const ctx = source.source_context as any;
                      const sourceIndex = index + 1;
                      return (
                        <li
                          key={sourceIndex}
                          id={`web-source-${sourceIndex}`}
                          className="flex items-start gap-4 p-4 rounded-md border border-skin-dark bg-skin transition-colors hover:bg-skin-dark/20"
                        >
                          <span className="flex-shrink-0 inline-flex items-center justify-center rounded-full bg-accent/10 w-7 h-7 text-xs font-bold text-accent border border-accent/20 mt-0.5">
                            {sourceIndex}
                          </span>
                          <div className="flex flex-col">
                            {ctx?.url ? (
                              <a
                                href={ctx.url}
                                target="_blank"
                                rel="noreferrer"
                                className="text-lg font-medium text-text-primary hover:text-accent transition-colors underline decoration-accent/30 underline-offset-4"
                              >
                                {ctx.title || ctx.url}
                              </a>
                            ) : (
                              <span className="text-lg font-medium text-text-primary">
                                {ctx?.title || "Neznámý zdroj"}
                              </span>
                            )}
                            {ctx?.url && (
                              <span className="text-sm text-text-muted mt-1 break-all">
                                {ctx.url}
                              </span>
                            )}
                          </div>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              )}
            </div>
          )}
        </article>
      </main>

      {modalUtteranceId && (
        <TranscriptModal
          utteranceId={modalUtteranceId}
          transcript={transcript || null}
          onClose={() => setModalUtteranceId(null)}
        />
      )}
    </div>
  );
}
