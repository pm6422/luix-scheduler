import { useNavigate } from "react-router-dom";
import {
  AccountHubGroup,
  AccountHubRow,
  Avatar,
  Badge,
  ConfirmDialog,
} from "@luixtech/ui";
import {
  AltArrowRightLinear,
  Logout2BoldDuotone,
  PaletteBoldDuotone,
  SettingsBoldDuotone,
  ShieldCheckBoldDuotone,
  UserBoldDuotone,
} from "solar-icon-set";
import { useAuth } from "@/lib/auth-context";

export function MobileAccountHub() {
  const { user, authMode } = useAuth();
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
      <div className="w-full bg-card/95 border border-border/40 rounded-2xl p-4 shadow-sm relative overflow-hidden">
        <div className="absolute top-0 right-0 w-32 h-32 bg-primary/5 rounded-full blur-2xl pointer-events-none" />
        <div className="flex items-center gap-3.5 relative z-10">
          <Avatar className="size-14 ring-1 ring-border shrink-0">
            {user?.picture ? (
              <img
                src={user.picture}
                alt={user.name}
                referrerPolicy="no-referrer"
                className="h-full w-full object-cover"
              />
            ) : (
              <div className="flex h-full w-full items-center justify-center bg-muted">
                <UserBoldDuotone size={24} className="text-muted-foreground" />
              </div>
            )}
          </Avatar>
          <div className="flex flex-col min-w-0 flex-1">
            <div className="flex items-center gap-2">
              <h2 className="text-base font-black tracking-tight truncate leading-tight text-foreground">
                {user?.name || "User"}
              </h2>
              <Badge
                className={
                  user?.isAdmin
                    ? "bg-emerald-500/15 text-emerald-500 border border-emerald-500/30 text-[8px] font-black uppercase px-1.5 py-0 h-4 shrink-0"
                    : "bg-secondary text-secondary-foreground border-0 text-[8px] font-black uppercase px-1.5 py-0 h-4 shrink-0"
                }
              >
                {user?.isAdmin ? "Admin" : "Viewer"}
              </Badge>
            </div>
            <p className="text-xs font-medium text-muted-foreground/80 truncate mt-0.5">
              {user?.email}
            </p>
          </div>
        </div>
      </div>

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
