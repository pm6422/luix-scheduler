import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { PageHeader, cn } from "@luixtech/ui";
import { useAuth } from "@/lib/auth-context";

interface SettingsTab {
  key: string;
  label: string;
  href: string;
}

export function SettingsLayout() {
  const { user } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();

  const tabs: SettingsTab[] = [
    ...(user?.isAdmin
      ? [
          {
            key: "credentials",
            label: "Credentials",
            href: "/settings/credentials",
          },
          {
            key: "variables",
            label: "Variables",
            href: "/settings/variables",
          },
        ]
      : []),
    {
      key: "alerts",
      label: "Alerts",
      href: "/settings/alerts",
    },
  ];

  const activeTab =
    tabs.find((t) => location.pathname === t.href)?.key ?? tabs[0]?.key ?? "";

  return (
    <div className="space-y-6 pb-8 font-sans">
      <PageHeader
        title="Settings"
        description="Configure authentication credentials, environment variables, and alert notification channels."
      />

      <div className="inline-flex items-center gap-1 rounded-xl bg-muted/40 p-1 overflow-x-auto no-scrollbar max-w-full">
        {tabs.map((tab) => (
          <button
            key={tab.key}
            type="button"
            onClick={() => navigate(tab.href)}
            className={cn(
              "rounded-lg px-3.5 py-1.5 text-xs whitespace-nowrap shrink-0 transition-colors",
              activeTab === tab.key
                ? "bg-card text-foreground font-semibold shadow-xs"
                : "text-muted-foreground hover:text-foreground",
            )}
          >
            {tab.label}
          </button>
        ))}
      </div>

      <Outlet />
    </div>
  );
}
