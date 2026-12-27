import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { SideNavLayout } from "@luixtech/ui";
import {
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { MobileAccountHub } from "./mobile-account-hub";

const SECTIONS = [
  {
    title: "Display Preferences",
    href: "/account",
    aliases: ["/account/", "/account/settings"],
    icon: <SettingsBoldDuotone size={18} />,
  },
  {
    title: "Appearance",
    href: "/account/appearance",
    icon: <PaletteBoldDuotone size={18} />,
  },
];

export function AccountLayout() {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const isHub = /^\/account\/?$/.test(pathname);

  return (
    <SideNavLayout
      title="Account Settings"
      description="Update your account, preferences, and appearance."
      items={SECTIONS}
      pathname={pathname}
      onNavigate={navigate}
      mobileHub={isHub && <MobileAccountHub />}
      mobileNav={false}
    >
      <Outlet />
    </SideNavLayout>
  );
}
