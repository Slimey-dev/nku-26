import React from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
  Outlet,
  Link,
} from "@tanstack/react-router";
import { AdminIngestPage } from "./pages/AdminIngest";
import { AdminBatchIngestPage } from "./pages/AdminBatchIngest";
import { AdminSummarizePage } from "./pages/AdminSummarize";
import { SessionTranscriptBrowserPage } from "./pages/SessionTranscriptBrowser";
import { MemberSeatMapPage } from "./pages/MemberSeatMap";
import { MemberScrapePage } from "./pages/MemberScrape";
import { AdminEnrichPage } from "./pages/AdminEnrich";
import "./index.css";

const queryClient = new QueryClient();

function Layout() {
  return (
    <div className="min-h-screen p-6">
      <header className="mb-6 rounded-xl bg-white/70 p-4 shadow-sm backdrop-blur">
        <h1 className="m-0 text-2xl font-bold">GovPolicy Portal</h1>
        <nav className="mt-2 flex gap-4 text-sm">
          <Link to="/" className="text-accent">
            Home
          </Link>
          <Link to="/jobs" className="text-accent">
            Jobs
          </Link>
          <Link to="/admin/ingest" className="text-accent">
            Ingest Session
          </Link>
          <Link to="/admin/batch" className="text-accent">
            Ingest All
          </Link>
          <Link to="/admin/summarize" className="text-accent">
            Summarize
          </Link>
          <Link to="/admin/enrich" className="text-accent">
            Enrich
          </Link>
          <Link to="/sessions" className="text-accent">
            Transcripts
          </Link>
          <Link to="/seats" className="text-accent">
            Seats
          </Link>
          <Link to="/admin/member-scrape" className="text-accent">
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

function HomePage() {
  return <p>Hackathon scaffold ready. API, jobs, and infra are wired.</p>;
}

function JobsPage() {
  return <p>Job explorer placeholder. Next step is domain workflow UI.</p>;
}

const rootRoute = createRootRoute({ component: Layout });
const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: HomePage,
});
const jobsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/jobs",
  component: JobsPage,
});
const adminIngestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/ingest",
  component: AdminIngestPage,
});
const adminBatchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/batch",
  component: AdminBatchIngestPage,
});
const adminSummarizeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/summarize",
  component: AdminSummarizePage,
});
const sessionsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/sessions",
  component: SessionTranscriptBrowserPage,
});
const seatsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/seats",
  component: MemberSeatMapPage,
});
const memberScrapeRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/member-scrape",
  component: MemberScrapePage,
});
const adminEnrichRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin/enrich",
  component: AdminEnrichPage,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  jobsRoute,
  adminIngestRoute,
  adminBatchRoute,
  adminSummarizeRoute,
  sessionsRoute,
  seatsRoute,
  memberScrapeRoute,
  adminEnrichRoute,
]);
const router = createRouter({ routeTree });

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  </React.StrictMode>,
);
