import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { DisplayPreferencesForm, PageHeader } from "@luixtech/ui";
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
      <PageHeader
        title="Display Preferences"
        description="Update your account settings. Set your preferred timezone and time format."
        onBack={() => navigate("/account")}
        backMobileOnly
        showSeparator
      />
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
