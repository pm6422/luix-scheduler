import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { DisplayPreferencesForm, PageHeader } from "@luixtech/ui";
import { accountApi } from "@/lib/api";
import { useAuth } from "@/lib/auth-context";

export function AccountSettingsView() {
  const { user, refetch } = useAuth();
  const navigate = useNavigate();

  const { data: timezones = [] } = useQuery({
    queryKey: ["account", "timezones"],
    queryFn: accountApi.listTimezones,
  });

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
        timezones={timezones}
        onSave={async (values) => {
          await accountApi.updatePreferences(values);
          refetch();
        }}
      />
    </div>
  );
}
