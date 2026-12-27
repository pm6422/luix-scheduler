import { lazy, Suspense, useEffect, useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import axios from "axios";
import { Navigate, Route, Routes } from "react-router-dom";
import { RouteLoading, useSilentSignIn } from "@luixtech/ui";
import { accountApi, api, authApi } from "@/lib/api";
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
    // The session may have ended in another tab.
    refetchOnWindowFocus: "always",
  });

  // A 401 means that the session ended, for example by signing out of another app; asking for the
  // user again shows the sign-in page.
  useEffect(() => {
    const id = api.interceptors.response.use(undefined, (error: unknown) => {
      if (axios.isAxiosError(error) && error.response?.status === 401) {
        void refetch();
      }
      return Promise.reject(error);
    });
    return () => api.interceptors.response.eject(id);
  }, [refetch]);

  const isLoading = configLoading || userLoading;
  const authMode = authConfig?.mode ?? "oidc";
  const oidcLoginUrl =
    authConfig?.oidcLoginUrl ?? "/oauth2/authorization/passport";
  const oidcOrigin = authConfig?.oidcOrigin ?? null;

  // Uses the account that is signed in to another LuixTech app, without a click on the sign-in button.
  // The server answers null when nobody is signed in; undefined means that it did not answer.
  const leaving = useSilentSignIn(
    user === null ? false : user?.isAuthenticated,
    authConfig?.mode === "oidc" ? oidcLoginUrl : undefined,
  );

  const rolesManaged = authConfig?.rolesManaged ?? false;

  const authValue = useMemo(
    () => ({
      user: user ?? null,
      authMode,
      oidcLoginUrl,
      oidcOrigin,
      rolesManaged,
      loading: isLoading,
      refetch: () => {
        void refetch();
      },
      formatTime: (iso?: string | null) =>
        formatUserTime(iso, user?.timeZoneId, user?.timeFormatId ?? "24H"),
    }),
    [user, authMode, oidcLoginUrl, oidcOrigin, rolesManaged, isLoading, refetch],
  );

  const pageLoading = <RouteLoading text="Loading Luix Scheduler..." />;

  if (isLoading || leaving) {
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
                <Route path="*" element={<Navigate to="/" replace />} />
              </Route>
            </Routes>
          )}
      </Suspense>
    </AuthContext.Provider>
  );
}
