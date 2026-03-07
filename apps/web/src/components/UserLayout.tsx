import { Link, Outlet, useMatches } from "@tanstack/react-router";
import { cn } from "../lib/utils";

const NAV_ITEMS = [
  { to: "/", label: "Domů" },
  { to: "/schuze", label: "Schůze" },
  { to: "/poslanci", label: "Poslanci" },
  { to: "/hlasovani", label: "Hlasování" },
  { to: "/fact-checky", label: "Fact-checky" },
  { to: "/mapa", label: "Mapa sezení" },
] as const;

export function UserLayout() {
  const matches = useMatches();
  const currentPath = matches[matches.length - 1]?.pathname ?? "/";

  return (
    <div className="min-h-screen bg-[#f7f7f2]">
      {/* Header */}
      <header className="sticky top-0 z-30 border-b border-gray-200 bg-white/80 backdrop-blur">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-4 py-3">
          <Link to="/" className="flex items-center gap-2">
            <span className="text-xl font-bold text-gray-900">
              Sněmovna pro lidi
            </span>
          </Link>

          <nav className="hidden items-center gap-1 md:flex">
            {NAV_ITEMS.map((item) => {
              const isActive =
                item.to === "/"
                  ? currentPath === "/"
                  : currentPath.startsWith(item.to);
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  className={cn(
                    "rounded-md px-3 py-1.5 text-sm transition-colors",
                    isActive
                      ? "bg-accent/10 font-medium text-accent"
                      : "text-gray-600 hover:bg-gray-100 hover:text-gray-900",
                  )}
                >
                  {item.label}
                </Link>
              );
            })}
          </nav>

          <Link
            to="/admin/ingest"
            className="rounded border border-gray-300 px-3 py-1.5 text-xs text-gray-500 transition-colors hover:bg-gray-50 hover:text-gray-700"
          >
            Administrace
          </Link>
        </div>

        {/* Mobile nav */}
        <nav className="flex gap-1 overflow-x-auto border-t border-gray-100 px-4 py-2 md:hidden">
          {NAV_ITEMS.map((item) => {
            const isActive =
              item.to === "/"
                ? currentPath === "/"
                : currentPath.startsWith(item.to);
            return (
              <Link
                key={item.to}
                to={item.to}
                className={cn(
                  "whitespace-nowrap rounded-md px-3 py-1 text-xs",
                  isActive
                    ? "bg-accent/10 font-medium text-accent"
                    : "text-gray-500 hover:text-gray-700",
                )}
              >
                {item.label}
              </Link>
            );
          })}
        </nav>
      </header>

      {/* Content */}
      <main className="mx-auto max-w-6xl px-4 py-8">
        <Outlet />
      </main>

      {/* Footer */}
      <footer className="border-t border-gray-200 bg-white/60 py-6 text-center text-xs text-gray-400">
        <p>
          Data z{" "}
          <a
            href="https://www.psp.cz"
            target="_blank"
            rel="noopener noreferrer"
            className="text-accent hover:underline"
          >
            psp.cz
          </a>{" "}
          · NKU-26 Hackathon projekt
        </p>
      </footer>
    </div>
  );
}
