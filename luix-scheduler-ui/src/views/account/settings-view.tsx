import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import {
  BackButton,
  DisplayPreferencesForm,
  Separator,
} from "@luixtech/ui";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export function AccountSettingsView() {
  const { user, authMode, oidcOrigin, refetch } = useAuth();
  const navigate = useNavigate();
  const [providerIconFailed, setProviderIconFailed] = useState(false);

  const { data: timezones = [] } = useQuery({
    queryKey: ["account", "timezones"],
    queryFn: accountApi.listTimezones,
  });

  const providerIconUrl =
    authMode === "oidc" && oidcOrigin
      ? `${oidcOrigin}/assets/images/logos/logo-with-text.svg`
      : null;
  const showProviderLogo = Boolean(providerIconUrl && !providerIconFailed);

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-1">
          <h1 className="text-xl sm:text-2xl md:text-3xl font-black tracking-tight text-foreground">
            Display Preferences
          </h1>
          <p className="text-xs md:text-sm text-muted-foreground">
            Update your account settings. Set your preferred timezone and time
            format.
          </p>
        </div>
        <BackButton
          variant="icon"
          onClick={() => navigate("/account")}
          className="md:hidden shrink-0"
        />
      </div>
      <Separator />
      <DisplayPreferencesForm
        user={
          user
            ? {
                ...user,
                roleLabel: user.isAdmin ? "ADMIN" : "VIEWER",
              }
            : null
        }
        authProviderLabel={
          authMode === "local"
            ? "Local account"
            : showProviderLogo
              ? " "
              : "Luix Passport"
        }
        authProviderIcon={
          showProviderLogo && providerIconUrl ? (
            <div className="flex flex-col items-end gap-1">
              <span className="text-[10px] font-semibold tracking-wider text-muted-foreground/70 uppercase leading-none">
                Signed in with
              </span>
              <img
                src={providerIconUrl}
                alt="Luix Passport"
                title="Signed in with Luix Passport"
                draggable={false}
                referrerPolicy="no-referrer"
                onError={() => setProviderIconFailed(true)}
                className="h-6 w-auto shrink-0 select-none"
              />
            </div>
          ) : undefined
        }
        timezones={timezones}
        onSave={async (values) => {
          await accountApi.updatePreferences(values);
          refetch();
        }}
      />
    </div>
  );
}
