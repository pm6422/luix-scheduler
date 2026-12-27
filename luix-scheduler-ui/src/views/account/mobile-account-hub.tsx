import { useNavigate } from "react-router-dom";
import {
  AccountHubGroup,
  AccountHubRow,
  AccountHubSignOut,
  AccountIdentityCard,
  switchAccountUrl,
} from "@luixtech/ui";
import {
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
  ShieldCheckIcon as ShieldCheckBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { useAuth } from "@/lib/auth-context";

export function MobileAccountHub() {
  const { user, authMode, oidcLoginUrl, oidcOrigin } = useAuth();
  const navigate = useNavigate();

  const handleSignOut = () => {
    const form = document.createElement("form");
    form.method = "POST";
    form.action = "/logout";
    document.body.appendChild(form);
    form.submit();
  };

  return (
    <div className="w-full space-y-4 font-sans pt-1">
      {/* 1. User Profile Hero Card */}
      <AccountIdentityCard
        name={user?.name || "User"}
        email={user?.email}
        picture={user?.picture}
        isAdmin={user?.isAdmin}
        roleLabel={user?.isAdmin ? "ADMIN" : "VIEWER"}
        authMode={authMode}
        oidcOrigin={oidcOrigin}
      />

      {/* 2. Settings & Preferences */}
      <AccountHubGroup title="Settings & Preferences">
        <AccountHubRow
          title="Display Preferences"
          description="Time zone & time format"
          icon={<SettingsBoldDuotone size={18} />}
          onClick={() => navigate("/account/settings")}
        />
        <AccountHubRow
          title="Appearance"
          description="Dark / light / system mode"
          icon={<PaletteBoldDuotone size={18} />}
          onClick={() => navigate("/account/appearance")}
        />
      </AccountHubGroup>

      {/* 3. System Administration (Admin Only, OIDC multi-user mode) */}
      {user?.isAdmin && authMode === "oidc" && (
        <AccountHubGroup title="System Administration">
          <AccountHubRow
            title="Admin Management"
            description="User accounts & access"
            icon={<ShieldCheckBoldDuotone size={18} />}
            iconClassName="bg-emerald-500/10 text-emerald-500"
            onClick={() => navigate("/admin")}
          />
        </AccountHubGroup>
      )}

      {/* 4. Sign Out Action */}
      <AccountHubSignOut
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
