import { lazy, Suspense, useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Navigate, Route, Routes } from "react-router-dom";
import { RouteLoading } from "@luixtech/ui";
import { accountApi, authApi } from "@/lib/api";
import { AuthContext, formatUserTime } from "@/lib/auth-context";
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
const AccountAppearanceView = lazy(() =>
  import("@/views/account/appearance-view").then((m) => ({
    default: m.AccountAppearanceView,
  })),
);
const AdminLayout = lazy(() =>
  import("@/views/admin").then((m) => ({ default: m.AdminLayout })),
);
const UserManagement = lazy(() =>
  import("@/views/admin/users").then((m) => ({ default: m.UserManagement })),
);

export function App() {
  const { data: authConfig, isLoading: configLoading } = useQuery({
    queryKey: ["auth", "config"],
    queryFn: authApi.getConfig,
    staleTime: Number.POSITIVE_INFINITY,
  });

  const { data: user, isLoading: userLoading, refetch } = useQuery({
    queryKey: ["account", "current"],
    queryFn: accountApi.getCurrentUser,
  });

  const isLoading = configLoading || userLoading;
  const authMode = authConfig?.mode ?? "oidc";
  const oidcLoginUrl =
    authConfig?.oidcLoginUrl ?? "/oauth2/authorization/passport?prompt=login";

  const authValue = useMemo(
    () => ({
      user: user ?? null,
      authMode,
      oidcLoginUrl,
      loading: isLoading,
      refetch: () => {
        void refetch();
      },
      formatTime: (iso?: string | null) =>
        formatUserTime(iso, user?.timeZoneId, user?.timeFormatId ?? "24H"),
    }),
    [user, authMode, oidcLoginUrl, isLoading, refetch],
  );

  const pageLoading = <RouteLoading text="Loading Luix Scheduler..." />;

  if (isLoading) {
    return pageLoading;
  }

  return (
    <AuthContext.Provider value={authValue}>
      <Suspense fallback={pageLoading}>
          {!user?.isAuthenticated ? (
            <Routes>
              <Route path="*" element={<LandingPage />} />
            </Routes>
          ) : (
            <Routes>
              <Route element={<AppLayout />}>
                <Route path="/" element={<DashboardPage />} />
                <Route path="/jobs" element={<JobsPage />} />
                <Route path="/logs" element={<LogsPage />} />
                <Route
                  path="/executions"
                  element={<Navigate to="/logs" replace />}
                />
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
                <Route
                  path="/credentials"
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
                  path="/alerts"
                  element={<Navigate to="/settings/alerts" replace />}
                />
                <Route path="/account" element={<AccountLayout />}>
                  <Route index element={<AccountSettingsView />} />
                  <Route path="settings" element={<AccountSettingsView />} />
                  <Route
                    path="appearance"
                    element={<AccountAppearanceView />}
                  />
                </Route>
                <Route
                  path="/admin"
                  element={
                    user.isAdmin && authMode === "oidc" ? (
                      <AdminLayout />
                    ) : (
                      <Navigate to="/" replace />
                    )
                  }
                >
                  <Route index element={<UserManagement />} />
                </Route>
                <Route
                  path="/users"
                  element={
                    user.isAdmin && authMode === "oidc" ? (
                      <Navigate to="/admin" replace />
                    ) : (
                      <Navigate to="/" replace />
                    )
                  }
                />
                <Route path="*" element={<Navigate to="/" replace />} />
              </Route>
            </Routes>
          )}
      </Suspense>
    </AuthContext.Provider>
  );
}
