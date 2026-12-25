import { Outlet, useLocation } from "react-router-dom";
import { Separator } from "@luixtech/ui";
import {
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { SubSidebar } from "@/components/sub-sidebar";
import { MobileAccountHub } from "./mobile-account-hub";

export function AccountLayout() {
  const location = useLocation();

  const isExactAccountHub =
    location.pathname === "/account" || location.pathname === "/account/";

  const sidebarNavItems = [
    {
      title: "Display Preferences",
      icon: <SettingsBoldDuotone size={18} />,
      href: "/account",
    },
    {
      title: "Appearance",
      icon: <PaletteBoldDuotone size={18} />,
      href: "/account/appearance",
    },
  ];

  return (
    <div className="flex flex-col w-full font-sans">
      {/* Mobile Hub View (1:1 with SkyTrading AccountLayout) */}
      <div className="block md:hidden w-full">
        {isExactAccountHub ? (
          <MobileAccountHub />
        ) : (
          <div className="w-full pt-1">
            <Outlet />
          </div>
        )}
      </div>

      {/* Desktop Split Layout View (1:1 with SkyTrading AccountLayout) */}
      <div className="hidden md:flex flex-col w-full">
        <div className="space-y-1">
          <h1 className="text-xl sm:text-2xl md:text-3xl font-black tracking-tight text-foreground">
            Account Settings
          </h1>
          <p className="text-xs md:text-sm text-muted-foreground">
            Update your account, preferences, and console appearance.
          </p>
        </div>
        <Separator className="my-6" />
        <div className="flex flex-1 flex-col space-y-8 lg:flex-row lg:space-x-6 lg:space-y-0 w-full">
          <aside className="lg:w-[200px] flex-none">
            <SubSidebar items={sidebarNavItems} />
          </aside>
          <div className="flex-1 min-w-0 max-w-2xl">
            <Outlet />
          </div>
        </div>
      </div>
    </div>
  );
}
