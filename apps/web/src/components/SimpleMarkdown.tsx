import type { ReactNode } from "react";

/**
 * Lightweight markdown-to-JSX renderer.
 * Handles: headings (#-####), **bold**, *italic*, [links](url),
 * unordered lists (- / *), ordered lists (1.), horizontal rules, paragraphs.
 * No external dependencies.
 */
export function SimpleMarkdown({ content }: { content: string }) {
  if (!content) return null;

  const lines = content.split("\n");
  const elements: ReactNode[] = [];
  let i = 0;
  let key = 0;

  while (i < lines.length) {
    const line = lines[i];

    // Blank lines
    if (line.trim() === "") {
      i++;
      continue;
    }

    // Horizontal rule
    if (/^[-*_]{3,}\s*$/.test(line.trim())) {
      elements.push(<hr key={key++} className="my-4 border-gray-200" />);
      i++;
      continue;
    }

    // Headings
    const headingMatch = line.match(/^(#{1,4})\s+(.+)/);
    if (headingMatch) {
      const level = headingMatch[1].length;
      const text = headingMatch[2];
      const Tag = (["h1","h2","h3","h4"] as const)[level - 1];
      const sizes: Record<number, string> = {
        1: "text-2xl font-bold mt-6 mb-3",
        2: "text-xl font-semibold mt-5 mb-2",
        3: "text-lg font-semibold mt-4 mb-2",
        4: "text-base font-medium mt-3 mb-1",
      };
      elements.push(
        <Tag key={key++} className={sizes[level]}>
          {renderInline(text)}
        </Tag>,
      );
      i++;
      continue;
    }

    // Unordered list
    if (/^\s*[-*]\s+/.test(line)) {
      const items: ReactNode[] = [];
      while (i < lines.length && /^\s*[-*]\s+/.test(lines[i])) {
        items.push(
          <li key={key++}>{renderInline(lines[i].replace(/^\s*[-*]\s+/, ""))}</li>,
        );
        i++;
      }
      elements.push(
        <ul key={key++} className="my-2 ml-5 list-disc space-y-1 text-gray-700">
          {items}
        </ul>,
      );
      continue;
    }

    // Ordered list
    if (/^\s*\d+[.)]\s+/.test(line)) {
      const items: ReactNode[] = [];
      while (i < lines.length && /^\s*\d+[.)]\s+/.test(lines[i])) {
        items.push(
          <li key={key++}>
            {renderInline(lines[i].replace(/^\s*\d+[.)]\s+/, ""))}
          </li>,
        );
        i++;
      }
      elements.push(
        <ol key={key++} className="my-2 ml-5 list-decimal space-y-1 text-gray-700">
          {items}
        </ol>,
      );
      continue;
    }

    // Paragraph (collect consecutive non-special lines)
    const paraLines: string[] = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !/^#{1,4}\s/.test(lines[i]) &&
      !/^\s*[-*]\s+/.test(lines[i]) &&
      !/^\s*\d+[.)]\s+/.test(lines[i]) &&
      !/^[-*_]{3,}\s*$/.test(lines[i].trim())
    ) {
      paraLines.push(lines[i]);
      i++;
    }
    if (paraLines.length > 0) {
      elements.push(
        <p key={key++} className="my-2 leading-relaxed text-gray-700">
          {renderInline(paraLines.join(" "))}
        </p>,
      );
    }
  }

  return <div className="prose-custom">{elements}</div>;
}

/** Render inline markdown: **bold**, *italic*, [link](url), `code` */
function renderInline(text: string): ReactNode {
  // Split by inline patterns and rebuild as React nodes
  const tokens: ReactNode[] = [];
  let remaining = text;
  let k = 0;

  while (remaining.length > 0) {
    // Bold **text**
    const boldMatch = remaining.match(/\*\*(.+?)\*\*/);
    // Italic *text*
    const italicMatch = remaining.match(/(?<!\*)\*(?!\*)(.+?)(?<!\*)\*(?!\*)/);
    // Link [text](url)
    const linkMatch = remaining.match(/\[([^\]]+)\]\(([^)]+)\)/);
    // Inline code `text`
    const codeMatch = remaining.match(/`([^`]+)`/);

    // Find earliest match
    const matches = [
      boldMatch && { type: "bold" as const, match: boldMatch },
      italicMatch && { type: "italic" as const, match: italicMatch },
      linkMatch && { type: "link" as const, match: linkMatch },
      codeMatch && { type: "code" as const, match: codeMatch },
    ]
      .filter(Boolean)
      .sort((a, b) => (a!.match.index ?? 0) - (b!.match.index ?? 0));

    if (matches.length === 0) {
      tokens.push(remaining);
      break;
    }

    const first = matches[0]!;
    const idx = first.match.index ?? 0;

    if (idx > 0) {
      tokens.push(remaining.slice(0, idx));
    }

    if (first.type === "bold") {
      tokens.push(<strong key={k++}>{first.match[1]}</strong>);
    } else if (first.type === "italic") {
      tokens.push(<em key={k++}>{first.match[1]}</em>);
    } else if (first.type === "link") {
      tokens.push(
        <a
          key={k++}
          href={first.match[2]}
          target="_blank"
          rel="noopener noreferrer"
          className="text-accent underline hover:text-teal-800"
        >
          {first.match[1]}
        </a>,
      );
    } else if (first.type === "code") {
      tokens.push(
        <code key={k++} className="rounded bg-gray-100 px-1 py-0.5 text-sm">
          {first.match[1]}
        </code>,
      );
    }

    remaining = remaining.slice(idx + first.match[0].length);
  }

  return tokens.length === 1 ? tokens[0] : <>{tokens}</>;
}
