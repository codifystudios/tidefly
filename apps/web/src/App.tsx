import { Authenticated, Refine } from "@refinedev/core";
import routerProvider from "@refinedev/react-router";
import { QueryClient } from "@tanstack/react-query";
import { lazy, Suspense, useState } from "react";
import { BrowserRouter, Navigate, Outlet, Route, Routes } from "react-router";
import { Toaster } from "sonner";

import { Loading } from "@/components/loading.tsx";
import { TooltipProvider } from "@/components/ui/tooltip.tsx";
import { authProvider } from "@/providers/auth-provider.ts";

const DashboardLayout = lazy(() => import("@/layouts/dashboard-layout.tsx"));
const Login = lazy(() => import("@/pages/login.tsx"));
const ChangePassword = lazy(() => import("@/pages/change-password.tsx"));
const Overview = lazy(() => import("@/pages/overview.tsx"));
const Containers = lazy(() => import("@/pages/containers.tsx"));
const Container = lazy(() => import("@/pages/container.tsx"));
const Deploy = lazy(() => import("@/pages/deploy.tsx"));
const Templates = lazy(() => import("@/pages/templates.tsx"));
const Projects = lazy(() => import("@/pages/projects.tsx"));
const NewProject = lazy(() => import("@/pages/new-project.tsx"));
const Project = lazy(() => import("@/pages/project.tsx"));
const Git = lazy(() => import("@/pages/git.tsx"));
const NewGit = lazy(() => import("@/pages/new-git.tsx"));
const Webhooks = lazy(() => import("@/pages/webhooks.tsx"));
const Images = lazy(() => import("@/pages/images.tsx"));
const Volumes = lazy(() => import("@/pages/volumes.tsx"));
const Networks = lazy(() => import("@/pages/networks.tsx"));
const Monitoring = lazy(() => import("@/pages/monitoring.tsx"));
const Servers = lazy(() => import("@/pages/servers.tsx"));
const WorkerLogs = lazy(() => import("@/pages/worker-logs.tsx"));
const Users = lazy(() => import("@/pages/users.tsx"));
const SettingsPage = lazy(() => import("@/pages/settings.tsx"));
const Backups = lazy(() => import("@/pages/backups.tsx"));

export function App() {
	// The plane pushes what changes, so nothing is asked for twice on its own.
	const [queryClient] = useState(
		() =>
			new QueryClient({
				defaultOptions: {
					queries: { staleTime: Infinity, refetchOnWindowFocus: false, refetchOnReconnect: false },
				},
			})
	);

	return (
		<BrowserRouter>
			<Refine
				routerProvider={routerProvider}
				authProvider={authProvider}
				resources={[
					{ name: "dashboard", list: "/dashboard" },
					{ name: "containers", list: "/dashboard/containers" },
				]}
				options={{ reactQuery: { clientConfig: queryClient }, disableTelemetry: true }}
			>
				<TooltipProvider>
					<Suspense fallback={<Loading />}>
						<Routes>
							<Route path="/login" element={<Login />} />
							<Route
								element={
									<Authenticated key="in" loading={<Loading />} redirectOnFail="/login">
										<Outlet />
									</Authenticated>
								}
							>
								<Route path="/change-password" element={<ChangePassword />} />
								<Route path="/dashboard" element={<DashboardLayout />}>
									<Route index element={<Overview />} />
									<Route path="containers" element={<Containers />} />
									<Route path="containers/:id" element={<Container />} />
									<Route path="containers/new" element={<Deploy />} />
									<Route path="containers/templates" element={<Templates />} />
									<Route path="projects" element={<Projects />} />
									<Route path="projects/new" element={<NewProject />} />
									<Route path="projects/:id" element={<Project />} />
									<Route path="git" element={<Git />} />
									<Route path="git/new" element={<NewGit />} />
									<Route path="webhooks" element={<Webhooks />} />
									<Route path="images" element={<Images />} />
									<Route path="volumes" element={<Volumes />} />
									<Route path="networks" element={<Networks />} />
									<Route path="monitoring" element={<Monitoring />} />
									<Route path="servers" element={<Servers />} />
									<Route path="servers/:id/logs" element={<WorkerLogs />} />
									<Route path="users" element={<Users />} />
									<Route path="settings" element={<SettingsPage />} />
									<Route path="backups" element={<Backups />} />
									<Route path="*" element={<Navigate to="/dashboard" replace />} />
								</Route>
							</Route>
							<Route path="*" element={<Navigate to="/dashboard" replace />} />
						</Routes>
					</Suspense>
					<Toaster position="bottom-right" richColors />
				</TooltipProvider>
			</Refine>
		</BrowserRouter>
	);
}
