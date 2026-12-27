import { useNavigate } from "react-router-dom";
import { AccountMenu, switchAccountUrl } from "@luixtech/ui";
import {
  ShieldCheckIcon as ShieldCheckBoldDuotone,
  UserIcon as UserBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { useAuth } from "@/lib/auth-context";

export function AccountNav() {
  const { user, authMode, oidcLoginUrl } = useAuth();
  const navigate = useNavigate();

  const handleSignOut = () => {
    const form = document.createElement("form");
    form.method = "POST";
    form.action = "/logout";
    document.body.appendChild(form);
    form.submit();
  };

  return (
    <div className="flex h-11 items-center rounded-full border border-border bg-card/80 p-0.5 shadow-xs backdrop-blur-md transition-all duration-300">
      <AccountMenu
        user={{
          name: user?.name,
          email: user?.email,
          picture: user?.picture,
        }}
        items={[
          {
            label: "Account Settings",
            icon: <UserBoldDuotone size={16} />,
            onSelect: () => navigate("/account"),
          },
          {
            label: "Admin Management",
            icon: <ShieldCheckBoldDuotone size={16} />,
            onSelect: () => navigate("/admin"),
            hidden: !user?.isAdmin || authMode !== "oidc",
          },
        ]}
        onSignOut={handleSignOut}
        onSwitchAccount={
          authMode === "oidc"
            ? () => window.location.assign(switchAccountUrl(oidcLoginUrl))
            : undefined
        }
      />
    </div>
  );
}
