import { LuixTechFooter, MobileNav, TopNav } from "@luixtech/ui";
import { Link, Outlet, useLocation } from "react-router-dom";
import {
  ClockCircleIcon as ClockCircleBoldDuotone,
  DocumentTextIcon as DocumentTextBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
  UserIcon as UserBoldDuotone,
  Widget2Icon as Widget2BoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { AccountNav } from "@/components/account-nav";
import { RunTrackerProvider } from "@/lib/run-tracker";

const NAV_ITEMS = [
  { title: "Dashboard", href: "/", icon: Widget2BoldDuotone },
  { title: "Jobs", href: "/jobs", icon: ClockCircleBoldDuotone },
  { title: "Logs", href: "/logs", icon: DocumentTextBoldDuotone },
  { title: "Settings", href: "/settings", icon: SettingsBoldDuotone },
];

const MOBILE_NAV_ITEMS = [
  ...NAV_ITEMS,
  { title: "Account", href: "/account", icon: UserBoldDuotone },
];

export function AppLayout() {
  const { pathname } = useLocation();

  return (
    <RunTrackerProvider>
      <div className="relative min-h-svh flex flex-col bg-background text-foreground w-full">
        {/* Sticky Top Header (Logo on all screens; TopNav + AccountNav on md+) */}
        <header className="flex sticky top-0 z-30 h-[calc(env(safe-area-inset-top,0px)+3rem)] md:h-[calc(env(safe-area-inset-top,0px)+3.5rem)] flex-none items-center gap-4 bg-background/90 backdrop-blur-md px-3 sm:px-5 lg:px-6 pb-1 pt-[calc(env(safe-area-inset-top,0px)+0.25rem)]">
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
            <TopNav
              items={NAV_ITEMS}
              pathname={pathname}
              linkComponent={Link}
            />
            <AccountNav />
          </div>
        </header>

        {/* Main Content */}
        <main className="flex-1 w-full max-w-7xl mx-auto px-3 sm:px-5 lg:px-6 py-3.5 md:py-5 pb-[calc(env(safe-area-inset-bottom,0px)+5.5rem)] md:pb-8">
          <Outlet />
        </main>

        <LuixTechFooter appName="Luix Scheduler" className="hidden md:block" />
        <MobileNav
          items={MOBILE_NAV_ITEMS}
          pathname={pathname}
          linkComponent={Link}
        />
      </div>
    </RunTrackerProvider>
  );
}
