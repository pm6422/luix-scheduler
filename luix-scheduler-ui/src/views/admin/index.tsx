import { Outlet, useLocation, useNavigate } from "react-router-dom";
import { BackButton, SideNavLayout } from "@luixtech/ui";
import { UserIcon as UserBoldDuotone } from "@solar-icons/react/bold-duotone";

const SECTIONS = [
  {
    title: "User Management",
    href: "/admin",
    icon: <UserBoldDuotone size={18} />,
  },
];

export function AdminLayout() {
  const { pathname } = useLocation();
  const navigate = useNavigate();

  return (
    <SideNavLayout
      title="Admin Management"
      description="View the accounts that have signed in and manage their access."
      items={SECTIONS}
      pathname={pathname}
      onNavigate={navigate}
      actions={
        <BackButton
          variant="icon"
          onClick={() => navigate("/account")}
          className="shrink-0 md:hidden"
        />
      }
    >
      <Outlet />
    </SideNavLayout>
  );
}
