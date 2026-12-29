import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { AccountSettingsLayout } from "@luixtech/ui";
import { useAuth } from "@/lib/auth-context";
import { MobileAccountHub } from "./mobile-account-hub";

export function AccountLayout() {
  const { pathname } = useLocation();
  const navigate = useNavigate();
  const { config } = useAuth();

  return (
    <AccountSettingsLayout
      pathname={pathname}
      onNavigate={navigate}
      oidcOrigin={config.oidcOrigin}
      mobileHub={<MobileAccountHub />}
    >
      <Outlet />
    </AccountSettingsLayout>
  );
}
