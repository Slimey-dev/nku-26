import React from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
  useParams,
} from "@tanstack/react-router";

// Layouts
import { UserLayout } from "./components/UserLayout";
import { AdminLayout } from "./components/AdminLayout";

// User-facing pages
import { HomePage } from "./pages/HomePage";
import { SessionListPage } from "./pages/SessionListPage";
import { SessionDetailPage } from "./pages/SessionDetailPage";
import { MemberListPage } from "./pages/MemberListPage";
import { MemberDetailPage } from "./pages/MemberDetailPage";
import { VoteListPage } from "./pages/VoteListPage";
import { VoteDetailPage } from "./pages/VoteDetailPage";
import { FactCheckListPage } from "./pages/FactCheckListPage";
import { MemberSeatMapPage } from "./pages/MemberSeatMap";

// Admin pages (existing)
import { AdminIngestPage } from "./pages/AdminIngest";
import { AdminBatchIngestPage } from "./pages/AdminBatchIngest";
import { AdminSummarizePage } from "./pages/AdminSummarize";
import { AdminEnrichPage } from "./pages/AdminEnrich";
import { MemberScrapePage } from "./pages/MemberScrape";
import { SessionTranscriptBrowserPage } from "./pages/SessionTranscriptBrowser";

import "./index.css";

const queryClient = new QueryClient();

// Param wrapper components
function SessionDetailWrapper() {
  const { sessionNumber } = useParams({ strict: false }) as { sessionNumber: string };
  return <SessionDetailPage sessionNumber={sessionNumber} />;
}
function MemberDetailWrapper() {
  const { memberId } = useParams({ strict: false }) as { memberId: string };
  return <MemberDetailPage memberId={memberId} />;
}
function VoteDetailWrapper() {
  const { voteId } = useParams({ strict: false }) as { voteId: string };
  return <VoteDetailPage voteId={voteId} />;
}

// ── Root: user-facing layout ──
const rootRoute = createRootRoute({ component: UserLayout });

// ── User routes ──
const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  component: HomePage,
});
const sessionListRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/schuze",
  component: SessionListPage,
});
const sessionDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/schuze/$sessionNumber",
  component: SessionDetailWrapper,
});
const memberListRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/poslanci",
  component: MemberListPage,
});
const memberDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/poslanci/$memberId",
  component: MemberDetailWrapper,
});
const voteListRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/hlasovani",
  component: VoteListPage,
});
const voteDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/hlasovani/$voteId",
  component: VoteDetailWrapper,
});
const factCheckRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/fact-checky",
  component: FactCheckListPage,
});
const seatMapRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/mapa",
  component: MemberSeatMapPage,
});

// ── Admin routes (under admin layout) ──
const adminRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "admin",
  component: AdminLayout,
});
const adminIngestRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/admin/ingest",
  component: AdminIngestPage,
});
const adminBatchRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/admin/batch",
  component: AdminBatchIngestPage,
});
const adminSummarizeRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/admin/summarize",
  component: AdminSummarizePage,
});
const adminEnrichRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/admin/enrich",
  component: AdminEnrichPage,
});
const memberScrapeRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/admin/member-scrape",
  component: MemberScrapePage,
});
const adminTranscriptsRoute = createRoute({
  getParentRoute: () => adminRoute,
  path: "/admin/transcripts",
  component: SessionTranscriptBrowserPage,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  sessionListRoute,
  sessionDetailRoute,
  memberListRoute,
  memberDetailRoute,
  voteListRoute,
  voteDetailRoute,
  factCheckRoute,
  seatMapRoute,
  adminRoute.addChildren([
    adminIngestRoute,
    adminBatchRoute,
    adminSummarizeRoute,
    adminEnrichRoute,
    memberScrapeRoute,
    adminTranscriptsRoute,
  ]),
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
