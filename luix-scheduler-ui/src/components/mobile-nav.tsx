import { Link, useLocation } from "react-router-dom";
import { cn } from "@luixtech/ui";
import {
  ClockCircleIcon as ClockCircleBoldDuotone,
  DocumentTextIcon as DocumentTextBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
  UserIcon as UserBoldDuotone,
  Widget2Icon as Widget2BoldDuotone,
} from "@solar-icons/react/bold-duotone";

export function MobileNav() {
  const location = useLocation();

  const navItems = [
    { title: "Dashboard", href: "/", icon: Widget2BoldDuotone },
    { title: "Jobs", href: "/jobs", icon: ClockCircleBoldDuotone },
    {
      title: "Logs",
      href: "/logs",
      icon: DocumentTextBoldDuotone,
    },
    { title: "Settings", href: "/settings", icon: SettingsBoldDuotone },
    { title: "Account", href: "/account", icon: UserBoldDuotone },
  ];

  return (
    <div className="fixed bottom-[calc(env(safe-area-inset-bottom,0px)+0.625rem)] inset-x-2 sm:inset-x-4 max-w-lg mx-auto z-50 h-15 rounded-2xl md:hidden font-sans border border-border bg-card/95 backdrop-blur-xl shadow-lg shadow-black/5 dark:shadow-black/40">
      <div className="grid grid-cols-5 h-full w-full items-center px-1">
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
                  "text-[10px] font-bold tracking-tight w-full text-center transition-all duration-200 leading-none mt-0.5 truncate",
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
