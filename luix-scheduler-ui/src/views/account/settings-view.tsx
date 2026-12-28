import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { DisplayPreferencesForm, SideNavSection } from "@luixtech/ui";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export function AccountSettingsView() {
  const { user, config, refetch } = useAuth();
  const navigate = useNavigate();

  const { data: timeZones = [] } = useQuery({
    queryKey: ["account", "time-zones"],
    queryFn: accountApi.getTimeZones,
    staleTime: Number.POSITIVE_INFINITY,
  });

  const roleLabel = user?.isAdmin ? "ADMIN" : "VIEWER";

  return (
    <SideNavSection
      title="Display Preferences"
      description="Set your preferred time zone and time format."
      onBack={() => navigate("/account")}
    >
      <DisplayPreferencesForm
        authMode={config.mode}
        oidcOrigin={config.oidcOrigin}
        user={
          user
            ? {
                ...user,
                roleLabel,
              }
            : null
        }
        timeZones={timeZones}
        onSave={async (values) => {
          await accountApi.updatePreferences(values);
          refetch();
        }}
      />
    </SideNavSection>
  );
}
