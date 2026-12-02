import { Link, useLocation } from "react-router-dom";
import { cn } from "@luixtech/ui";
import {
  BellBoldDuotone,
  ClockCircleBoldDuotone,
  DocumentTextBoldDuotone,
  ShieldKeyholeBoldDuotone,
  UserBoldDuotone,
  Widget2BoldDuotone,
} from "solar-icon-set";
import { useAuth } from "@/lib/auth-context";

export function MobileNav() {
  const location = useLocation();
  const { user } = useAuth();

  const navItems = [
    { title: "Dashboard", href: "/", icon: Widget2BoldDuotone },
    { title: "Jobs", href: "/jobs", icon: ClockCircleBoldDuotone },
    {
      title: "Logs",
      href: "/logs",
      icon: DocumentTextBoldDuotone,
    },
    ...(user?.isAdmin
      ? [
          {
            title: "Credentials",
            href: "/credentials",
            icon: ShieldKeyholeBoldDuotone,
          },
        ]
      : []),
    { title: "Alerts", href: "/alerts", icon: BellBoldDuotone },
    { title: "Account", href: "/account", icon: UserBoldDuotone },
  ];

  return (
    <div className="fixed bottom-[calc(env(safe-area-inset-bottom,0px)+0.625rem)] inset-x-2 sm:inset-x-4 max-w-lg mx-auto z-50 h-15 rounded-2xl md:hidden font-sans border border-border bg-card/95 backdrop-blur-xl shadow-lg shadow-black/5 dark:shadow-black/40">
      <div
        className={cn(
          "grid h-full w-full items-center px-1",
          navItems.length === 6 ? "grid-cols-6" : "grid-cols-5",
        )}
      >
        {navItems.map((item) => {
          const isActive =
            location.pathname === item.href ||
            (item.href !== "/" && location.pathname.startsWith(item.href));
          return (
            <Link
              key={item.href}
              to={item.href}
              className={cn(
                "relative inline-flex flex-col items-center justify-center py-1.5 px-0.5 rounded-2xl group active:scale-95 transition-all duration-200 touch-manipulation min-w-0",
                isActive
                  ? "text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              {isActive && (
                <span className="absolute -inset-x-0.5 inset-y-0.5 -z-10 rounded-xl bg-accent animate-in fade-in zoom-in-95 duration-200" />
              )}
              <div className="relative mb-0.5">
                <item.icon
                  size={22}
                  className={cn(
                    "transition-all duration-200 group-active:scale-90",
                    isActive
                      ? "scale-105 text-foreground"
                      : "text-muted-foreground group-hover:text-foreground",
                  )}
                />
              </div>
              <span
                className={cn(
                  "text-[8.5px] font-black uppercase tracking-tighter w-full text-center transition-all duration-200 leading-none mt-0.5 truncate",
                  isActive
                    ? "text-foreground"
                    : "text-muted-foreground group-hover:text-foreground",
                )}
              >
                {item.title}
              </span>
            </Link>
          );
        })}
      </div>
    </div>
  );
}
