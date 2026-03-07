import { Outlet } from "@tanstack/react-router";
import { Navbar } from "../components/public/Navbar";
import { Footer } from "../components/public/Footer";

export function PublicLayout() {
  return (
    <div className="flex min-h-screen flex-col bg-skin text-text-primary font-sans selection:bg-accent/30 selection:text-text-primary">
      <Navbar />
      <main className="flex-1">
        <Outlet />
      </main>
      <Footer />
    </div>
  );
}
