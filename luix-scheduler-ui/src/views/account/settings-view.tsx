import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import {
  BackButton,
  DisplayPreferencesForm,
  Separator,
} from "@luixtech/ui";
import { AccountIdentityCard } from "@/components/account-identity-card";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export function AccountSettingsView() {
  const { user, authMode, oidcOrigin, refetch } = useAuth();
  const navigate = useNavigate();

  const { data: timezones = [] } = useQuery({
    queryKey: ["account", "timezones"],
    queryFn: accountApi.listTimezones,
  });

  const roleLabel = user?.isAdmin ? "ADMIN" : "VIEWER";

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-1">
          <h2 className="text-xl sm:text-2xl font-black tracking-tight text-foreground">
            Display Preferences
          </h2>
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
      {user && (
        <AccountIdentityCard
          name={user.name}
          email={user.email}
          picture={user.picture}
          isAdmin={user.isAdmin}
          roleLabel={roleLabel}
          authMode={authMode}
          oidcOrigin={oidcOrigin}
        />
      )}
      <DisplayPreferencesForm
        showIdentityCard={false}
        user={
          user
            ? {
                ...user,
                roleLabel,
              }
            : null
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
