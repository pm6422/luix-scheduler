import { useNavigate } from "react-router-dom";
import {
  AccountHubGroup,
  AccountHubRow,
  AccountHubSignOut,
  AccountIdentityCard,
  accountSwitcher,
  signOut,
  AccountHubPreferences,
} from "@luixtech/ui";
import {
  ShieldCheckIcon as ShieldCheckBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import { useAuth } from "@/lib/auth-context";

export function MobileAccountHub() {
  const { user, config } = useAuth();
  const navigate = useNavigate();

  return (
    <div className="w-full space-y-4 font-sans pt-1">
      {/* 1. User Profile Hero Card */}
      <AccountIdentityCard
        name={user?.name || "User"}
        email={user?.email}
        picture={user?.picture}
        isAdmin={user?.isAdmin}
        roleLabel={user?.isAdmin ? "ADMIN" : "VIEWER"}
        authMode={config.mode}
        oidcOrigin={config.oidcOrigin}
      />

      {/* 2. Settings & Preferences */}
      <AccountHubPreferences />

      {/* 3. System Administration (Admin Only, OIDC multi-user mode) */}
      {user?.isAdmin && config.mode === "oidc" && (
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
        onSignOut={signOut}
        onSwitchAccount={accountSwitcher(config.oidcLoginUrl)}
      />
    </div>
  );
}
