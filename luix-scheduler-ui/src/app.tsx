import { lazy, Suspense, useMemo } from "react";
import { Navigate, Route, Routes } from "react-router-dom";
import {
  AccountAppearance,
  formatUserTime,
  RouteLoading,
  ServerUnreachable,
  useSession,
} from "@luixtech/ui";
import { accountApi, http, authApi } from "@/lib/api";
import { AuthContext } from "@/lib/auth-context";
import { AppLayout } from "@/components/app-layout";

const LandingPage = lazy(() =>
  import("@/views/landing-page").then((m) => ({ default: m.LandingPage })),
);
const DashboardPage = lazy(() =>
  import("@/views/dashboard-page").then((m) => ({ default: m.DashboardPage })),
);
const JobsPage = lazy(() =>
  import("@/views/jobs-page").then((m) => ({ default: m.JobsPage })),
);
const LogsPage = lazy(() =>
  import("@/views/logs-page").then((m) => ({
    default: m.LogsPage,
  })),
);
const CredentialsPage = lazy(() =>
  import("@/views/credentials-page").then((m) => ({
    default: m.CredentialsPage,
  })),
);
const VariablesPage = lazy(() =>
  import("@/views/variables-page").then((m) => ({
    default: m.VariablesPage,
  })),
);
const AlertsPage = lazy(() =>
  import("@/views/alerts-page").then((m) => ({ default: m.AlertsPage })),
);
const SettingsLayout = lazy(() =>
  import("@/views/settings").then((m) => ({ default: m.SettingsLayout })),
);
const AccountLayout = lazy(() =>
  import("@/views/account").then((m) => ({ default: m.AccountLayout })),
);
const AccountSettingsView = lazy(() =>
  import("@/views/account/settings-view").then((m) => ({
    default: m.AccountSettingsView,
  })),
);
const AdminLayout = lazy(() =>
  import("@/views/admin").then((m) => ({ default: m.AdminLayout })),
);
const UserManagement = lazy(() =>
  import("@/views/admin/users").then((m) => ({ default: m.UserManagement })),
);

export function App() {
  const { loading, config, user, refetch, retry } = useSession({
    getConfig: authApi.getConfig,
    getCurrentUser: accountApi.getCurrentUser,
    http,
  });

  const authValue = useMemo(
    () =>
      config && {
        user: user ?? null,
        config,
        refetch,
        formatTime: (iso?: string | null) =>
          formatUserTime(iso, user ?? undefined) || "-",
      },
    [user, config, refetch],
  );

  const pageLoading = <RouteLoading text="Loading Luix Scheduler..." />;

  if (loading) {
    return pageLoading;
  }
  if (!authValue || user === undefined) {
    return <ServerUnreachable onRetry={retry} />;
  }

  return (
    <AuthContext.Provider value={authValue}>
      <Suspense fallback={pageLoading}>
          {!user ? (
            <Routes>
              <Route path="*" element={<LandingPage />} />
            </Routes>
          ) : (
            <Routes>
              <Route element={<AppLayout />}>
                <Route path="/" element={<DashboardPage />} />
                <Route path="/jobs" element={<JobsPage />} />
                <Route path="/logs" element={<LogsPage />} />
                <Route path="/settings" element={<SettingsLayout />}>
                  <Route
                    index
                    element={
                      <Navigate
                        to={
                          user.isAdmin
                            ? "/settings/credentials"
                            : "/settings/alerts"
                        }
                        replace
                      />
                    }
                  />
                  <Route
                    path="credentials"
                    element={
                      user.isAdmin ? (
                        <CredentialsPage />
                      ) : (
                        <Navigate to="/settings/alerts" replace />
                      )
                    }
                  />
                  <Route
                    path="variables"
                    element={
                      user.isAdmin ? (
                        <VariablesPage />
                      ) : (
                        <Navigate to="/settings/alerts" replace />
                      )
                    }
                  />
                  <Route path="alerts" element={<AlertsPage />} />
                </Route>
                <Route path="/account" element={<AccountLayout />}>
                  <Route index element={<AccountSettingsView />} />
                  <Route path="settings" element={<AccountSettingsView />} />
                  <Route path="appearance" element={<AccountAppearance themePicker="cards" />} />
                </Route>
                <Route
                  path="/admin"
                  element={
                    user.isAdmin && authValue.config.mode === "oidc" ? (
                      <AdminLayout />
                    ) : (
                      <Navigate to="/" replace />
                    )
                  }
                >
                  <Route index element={<UserManagement />} />
                </Route>
                <Route path="*" element={<Navigate to="/" replace />} />
              </Route>
            </Routes>
          )}
      </Suspense>
    </AuthContext.Provider>
  );
}
