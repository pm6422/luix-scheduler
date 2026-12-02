import { Link, Outlet } from "react-router-dom";
import { AccountNav } from "@/components/account-nav";
import { MobileNav } from "@/components/mobile-nav";
import { SiteFooter } from "@/components/site-footer";
import { TopNav, type TopNavLink } from "@/components/top-nav";
import { useAuth } from "@/lib/auth-context";

export function AppLayout() {
  const { user } = useAuth();

  const topNavLinks: TopNavLink[] = [
    { title: "Dashboard", href: "/" },
    { title: "Jobs", href: "/jobs" },
    { title: "Logs", href: "/logs" },
    ...(user?.isAdmin
      ? [{ title: "Credentials", href: "/credentials" }]
      : []),
    { title: "Alerts", href: "/alerts" },
  ];

  return (
    <div className="relative min-h-svh flex flex-col bg-background text-foreground w-full">
      {/* Sticky Top Header (Logo on all screens; TopNav + AccountNav on md+) */}
      <header className="flex sticky top-0 z-30 h-12 md:h-14 flex-none items-center gap-4 bg-background/90 backdrop-blur-md px-3 sm:px-5 lg:px-6 py-1">
        <Link
          to="/"
          aria-label="Luix Scheduler"
          className="inline-flex items-center shrink-0 transition-opacity hover:opacity-90"
        >
          <img
            src="/images/logo-with-text.svg"
            alt="Luix Scheduler"
            className="h-6 md:h-7 w-auto select-none"
          />
        </Link>

        <div className="hidden md:flex ml-auto items-center gap-4">
          <TopNav links={topNavLinks} />
          <AccountNav />
        </div>
      </header>

      {/* Main Content */}
      <main className="flex-1 w-full max-w-7xl mx-auto px-3 sm:px-5 lg:px-6 py-3.5 md:py-5 pb-[calc(env(safe-area-inset-bottom,0px)+5.5rem)] md:pb-8">
        <Outlet />
      </main>

      <SiteFooter />
      <MobileNav />
    </div>
  );
}
