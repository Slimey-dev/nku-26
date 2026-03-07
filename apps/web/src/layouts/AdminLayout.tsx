import { Outlet, Link } from "@tanstack/react-router";

export function AdminLayout() {
  return (
    <div className="min-h-screen bg-gray-50 p-6 text-gray-900 font-sans">
      <header className="mb-6 rounded-xl bg-white/70 p-4 shadow-sm backdrop-blur">
        <div className="flex justify-between items-center bg-white/70">
          <h1 className="m-0 text-2xl font-bold">GovPolicy Portal / Admin</h1>
          <Link to="/" className="text-sm text-gray-500 hover:text-gray-900">
            &larr; Zpět na web
          </Link>
        </div>
        <nav className="mt-4 flex flex-wrap gap-4 text-sm">
          <Link to="/admin/ingest" className="text-blue-600 hover:underline">
            Ingest Session
          </Link>
          <Link to="/admin/batch" className="text-blue-600 hover:underline">
            Ingest All
          </Link>
          <Link to="/admin/summarize" className="text-blue-600 hover:underline">
            Summarize
          </Link>
          <Link to="/admin/enrich" className="text-blue-600 hover:underline">
            Enrich
          </Link>
          <Link to="/admin/sessions" className="text-blue-600 hover:underline">
            Transcripts
          </Link>
          <Link to="/admin/seats" className="text-blue-600 hover:underline">
            Seats
          </Link>
          <Link
            to="/admin/member-scrape"
            className="text-blue-600 hover:underline"
          >
            Refresh Members
          </Link>
        </nav>
      </header>
      <main className="rounded-xl bg-white p-6 shadow-sm">
        <Outlet />
      </main>
    </div>
  );
}
