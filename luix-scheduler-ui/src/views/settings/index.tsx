import { Outlet } from "react-router-dom";
import { Separator } from "@luixtech/ui";
import { BellBoldDuotone, ShieldKeyholeBoldDuotone } from "solar-icon-set";
import { SubSidebar, type SubSidebarItem } from "@/components/sub-sidebar";
import { useAuth } from "@/lib/auth-context";

export function SettingsLayout() {
  const { user } = useAuth();

  const sidebarNavItems: SubSidebarItem[] = [
    ...(user?.isAdmin
      ? [
          {
            title: "Credentials",
            href: "/settings/credentials",
            icon: <ShieldKeyholeBoldDuotone size={18} />,
          },
        ]
      : []),
    {
      title: "Alerts",
      href: "/settings/alerts",
      icon: <BellBoldDuotone size={18} />,
    },
  ];

  return (
    <div className="flex flex-col w-full font-sans">
      <div className="space-y-1">
        <h1 className="text-xl sm:text-2xl md:text-3xl font-black tracking-tight text-foreground">
          Settings
        </h1>
        <p className="text-xs md:text-sm text-muted-foreground">
          Configure authentication credentials and alert notification channels.
        </p>
      </div>
      <Separator className="my-6" />
      <div className="flex flex-1 flex-col space-y-6 lg:flex-row lg:space-x-6 lg:space-y-0 w-full">
        <aside className="lg:w-[200px] flex-none">
          <SubSidebar items={sidebarNavItems} />
        </aside>
        <div className="flex-1 min-w-0 overflow-hidden">
          <Outlet />
        </div>
      </div>
    </div>
  );
}
