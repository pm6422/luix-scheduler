import { useNavigate } from "react-router-dom";
import {
  AccountHubGroup,
  AccountHubRow,
  ConfirmDialog,
} from "@luixtech/ui";
import {
  Logout2Icon as Logout2BoldDuotone,
  PaletteIcon as PaletteBoldDuotone,
  SettingsIcon as SettingsBoldDuotone,
  ShieldCheckIcon as ShieldCheckBoldDuotone,
} from "@solar-icons/react/bold-duotone";
import {
  AltArrowRightIcon as AltArrowRightLinear,
} from "@solar-icons/react/linear";
import { AccountIdentityCard } from "@/components/account-identity-card";
import { useAuth } from "@/lib/auth-context";

export function MobileAccountHub() {
  const { user, authMode, oidcOrigin } = useAuth();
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
          description="Timezone & time format"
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
            description="Users, roles & access control"
            icon={<ShieldCheckBoldDuotone size={18} />}
            iconClassName="bg-emerald-500/10 text-emerald-500"
            onClick={() => navigate("/admin")}
          />
        </AccountHubGroup>
      )}

      {/* 4. Sign Out Action */}
      <div className="w-full bg-card/95 border border-border/30 rounded-2xl overflow-hidden shadow-sm">
        <ConfirmDialog
          title="Sign Out?"
          message="Are you sure you want to log out from this device securely?"
          onClickYes={handleSignOut}
          variant="destructive"
          confirmText="Sign Out"
          cancelText="Cancel"
        >
          <button
            type="button"
            className="w-full flex items-center justify-between px-4 py-3 hover:bg-rose-500/10 active:bg-rose-500/20 transition-colors group cursor-pointer text-left"
          >
            <div className="flex items-center gap-3">
              <div className="size-8 rounded-xl bg-rose-500/10 flex items-center justify-center shrink-0">
                <Logout2BoldDuotone size={18} className="text-rose-500" />
              </div>
              <div className="flex flex-col">
                <span className="text-xs font-bold text-rose-500">
                  Sign Out
                </span>
                <span className="text-[10px] text-muted-foreground/70 font-medium">
                  Log out from this device securely
                </span>
              </div>
            </div>
            <AltArrowRightLinear
              size={14}
              className="text-rose-500/50 group-hover:text-rose-500 transition-colors"
            />
          </button>
        </ConfirmDialog>
      </div>
    </div>
  );
}
