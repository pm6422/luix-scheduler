import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { DisplayPreferencesForm, SideNavSection } from "@luixtech/ui";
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
    <SideNavSection
      title="Display Preferences"
      description="Set your preferred time zone and time format."
      onBack={() => navigate("/account")}
    >
      <DisplayPreferencesForm
        authMode={authMode}
        oidcOrigin={oidcOrigin}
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
    </SideNavSection>
  );
}
