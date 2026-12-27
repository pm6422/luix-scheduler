import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { AccountSettingsLayout } from "@luixtech/ui";
import { MobileAccountHub } from "./mobile-account-hub";

export function AccountLayout() {
  const { pathname } = useLocation();
  const navigate = useNavigate();

  return (
    <AccountSettingsLayout
      pathname={pathname}
      onNavigate={navigate}
      mobileHub={<MobileAccountHub />}
    >
      <Outlet />
    </AccountSettingsLayout>
  );
}
