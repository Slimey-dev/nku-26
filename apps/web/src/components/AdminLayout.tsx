import { Link, Outlet } from "@tanstack/react-router";

const ADMIN_NAV = [
  { to: "/admin/ingest", label: "Ingest Session" },
  { to: "/admin/batch", label: "Ingest All" },
  { to: "/admin/summarize", label: "Summarize" },
  { to: "/admin/enrich", label: "Enrich" },
  { to: "/admin/member-scrape", label: "Refresh Members" },
  { to: "/admin/transcripts", label: "Transcripts" },
] as const;

export function AdminLayout() {
  return (
    <div>
      <div className="mb-6 rounded-xl border border-yellow-200 bg-yellow-50 p-4">
        <div className="flex items-center justify-between">
          <h2 className="text-lg font-bold text-yellow-800">
            ⚙️ Administrace
          </h2>
        </div>
        <nav className="mt-2 flex flex-wrap gap-4 text-sm">
          {ADMIN_NAV.map((item) => (
            <Link key={item.to} to={item.to} className="text-accent hover:underline">
              {item.label}
            </Link>
          ))}
        </nav>
      </div>
      <Outlet />
    </div>
  );
}
