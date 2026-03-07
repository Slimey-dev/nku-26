import React from "react";
import { createRoot } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
  redirect,
} from "@tanstack/react-router";
import { AdminIngestPage } from "./pages/AdminIngest";
import { AdminBatchIngestPage } from "./pages/AdminBatchIngest";
import { AdminSummarizePage } from "./pages/AdminSummarize";
import { SessionTranscriptBrowserPage } from "./pages/SessionTranscriptBrowser";
import { MemberSeatMapPage } from "./pages/MemberSeatMap";
import { MemberScrapePage } from "./pages/MemberScrape";
import { AdminEnrichPage } from "./pages/AdminEnrich";
import { AdminLayout } from "./layouts/AdminLayout";
import { PublicLayout } from "./layouts/PublicLayout";
import { HomePage } from "./pages/public/HomePage";
import { SessionSummaryPage } from "./pages/public/SessionSummaryPage";
import { SessionsListPage } from "./pages/public/SessionsListPage";
import { SeatingPage } from "./pages/public/SeatingPage";
import { fetchApiConfig } from "./lib/apiConfig";
import "./index.css";

const queryClient = new QueryClient();

const rootRoute = createRootRoute({});

// Public routes
const publicLayoutRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: "public",
  component: PublicLayout,
});

const indexRoute = createRoute({
  getParentRoute: () => publicLayoutRoute,
  path: "/",
  component: HomePage,
});

const sessionSummaryRoute = createRoute({
  getParentRoute: () => publicLayoutRoute,
  path: "/schuze/$id",
  component: SessionSummaryPage,
});

const sessionsListRoute = createRoute({
  getParentRoute: () => publicLayoutRoute,
  path: "/schuze",
  component: SessionsListPage,
});

const seatingRoute = createRoute({
  getParentRoute: () => publicLayoutRoute,
  path: "/zasedaci-poradek",
  component: SeatingPage,
});

// Admin routes
const adminLayoutRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/admin",
  component: AdminLayout,
  beforeLoad: async () => {
    const apiConfig = await fetchApiConfig();
    if (apiConfig.read_only) {
      throw redirect({ to: "/" });
    }
  },
});

const adminIndexRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/",
  component: () => <div className="text-gray-500">Vyberte nástroj z menu.</div>,
});

const adminIngestRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/ingest",
  component: AdminIngestPage,
});
const adminBatchRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/batch",
  component: AdminBatchIngestPage,
});
const adminSummarizeRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/summarize",
  component: AdminSummarizePage,
});
const sessionsRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/sessions",
  component: SessionTranscriptBrowserPage,
});
const seatsRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/seats",
  component: MemberSeatMapPage,
});
const memberScrapeRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/member-scrape",
  component: MemberScrapePage,
});
const adminEnrichRoute = createRoute({
  getParentRoute: () => adminLayoutRoute,
  path: "/enrich",
  component: AdminEnrichPage,
});

const routeTree = rootRoute.addChildren([
  publicLayoutRoute.addChildren([
    indexRoute,
    sessionSummaryRoute,
    sessionsListRoute,
    seatingRoute,
  ]),
  adminLayoutRoute.addChildren([
    adminIndexRoute,
    adminIngestRoute,
    adminBatchRoute,
    adminSummarizeRoute,
    adminEnrichRoute,
    sessionsRoute,
    seatsRoute,
    memberScrapeRoute,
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
