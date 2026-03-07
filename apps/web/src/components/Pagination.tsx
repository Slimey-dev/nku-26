import { cn } from "../lib/utils";

export function Pagination({
  offset,
  limit,
  total,
  onChange,
}: {
  offset: number;
  limit: number;
  total?: number;
  onChange: (newOffset: number) => void;
}) {
  const page = Math.floor(offset / limit) + 1;
  const totalPages = total != null ? Math.ceil(total / limit) : undefined;
  const hasPrev = offset > 0;
  const hasNext = total != null ? offset + limit < total : true;

  return (
    <div className="flex items-center justify-between pt-4">
      <button
        onClick={() => onChange(Math.max(0, offset - limit))}
        disabled={!hasPrev}
        className={cn(
          "rounded border px-3 py-1.5 text-sm",
          hasPrev
            ? "border-gray-300 hover:bg-gray-50"
            : "cursor-not-allowed border-gray-200 text-gray-400",
        )}
      >
        ← Předchozí
      </button>
      <span className="text-sm text-gray-500">
        Strana {page}
        {totalPages != null && ` z ${totalPages}`}
      </span>
      <button
        onClick={() => onChange(offset + limit)}
        disabled={!hasNext}
        className={cn(
          "rounded border px-3 py-1.5 text-sm",
          hasNext
            ? "border-gray-300 hover:bg-gray-50"
            : "cursor-not-allowed border-gray-200 text-gray-400",
        )}
      >
        Další →
      </button>
    </div>
  );
}
