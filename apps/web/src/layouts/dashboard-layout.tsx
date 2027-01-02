import { useLogout } from "@refinedev/core";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { LogOut, Monitor, Moon, Sun, UserIcon } from "lucide-react";
import { Fragment, Suspense, useEffect, useMemo } from "react";
import { Link, Navigate, Outlet, useLocation, useNavigate } from "react-router";

import { AppSidebar } from "@/components/app-sidebar.tsx";
import { Loading } from "@/components/loading.tsx";
import { Avatar, AvatarFallback } from "@/components/ui/avatar.tsx";
import {
	Breadcrumb,
	BreadcrumbItem,
	BreadcrumbLink,
	BreadcrumbList,
	BreadcrumbPage,
	BreadcrumbSeparator,
} from "@/components/ui/breadcrumb.tsx";
import { Button } from "@/components/ui/button.tsx";
import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuGroup,
	DropdownMenuItem,
	DropdownMenuLabel,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.tsx";
import { SidebarInset, SidebarProvider, SidebarTrigger } from "@/components/ui/sidebar.tsx";
import { NotificationBell } from "@/features/notifications/bell.tsx";
import { UpdateDialog } from "@/features/update/update-dialog.tsx";
import { dashboardApi } from "@/lib/api/v1/dashboard/index.ts";
import { isAdminPage } from "@/lib/features/auth/access.ts";
import { live } from "@/lib/live.ts";
import { setTheme } from "@/lib/theme.ts";
import { DashboardContext, type Dashboard } from "@/providers/dashboard.ts";

function Crumbs() {
	const segments = useLocation().pathname.split("/").filter(Boolean);
	return (
		<Breadcrumb>
			<BreadcrumbList>
				{segments.map((segment, i) => {
					const label = segment
						.split("-")
						.map((w) => w.charAt(0).toUpperCase() + w.slice(1))
						.join(" ");
					const href = `/${segments.slice(0, i + 1).join("/")}`;
					return (
						<Fragment key={href}>
							{i > 0 && <BreadcrumbSeparator />}
							<BreadcrumbItem>
								{i === segments.length - 1 ? (
									<BreadcrumbPage>{label}</BreadcrumbPage>
								) : (
									<BreadcrumbLink render={<Link to={href} />}>{label}</BreadcrumbLink>
								)}
							</BreadcrumbItem>
						</Fragment>
					);
				})}
			</BreadcrumbList>
		</Breadcrumb>
	);
}

function UserMenu({ user, isAdmin }: Pick<Dashboard, "user" | "isAdmin">) {
	const navigate = useNavigate();
	const { mutate: logout } = useLogout();
	const initials = (user.name || user.email || "U")
		.split(" ")
		.map((part) => part[0])
		.join("")
		.toUpperCase()
		.slice(0, 2);

	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<Button variant="ghost" size="icon" className="rounded-full" aria-label="Account menu" />
				}
			>
				<Avatar className="size-7">
					<AvatarFallback className="text-xs">{initials}</AvatarFallback>
				</Avatar>
			</DropdownMenuTrigger>
			<DropdownMenuContent align="end" className="w-56">
				<div className="px-2 py-1.5">
					<p className="text-sm font-medium">{user.name}</p>
					<p className="truncate text-xs text-muted-foreground">{user.email}</p>
				</div>
				<DropdownMenuSeparator />
				<DropdownMenuItem
					onClick={() => void navigate(isAdmin ? "/dashboard/settings" : "/change-password")}
				>
					<UserIcon /> {isAdmin ? "Profile" : "Change password"}
				</DropdownMenuItem>
				<DropdownMenuSeparator />
				<DropdownMenuGroup>
					<DropdownMenuLabel>Theme</DropdownMenuLabel>
					<DropdownMenuItem onClick={() => setTheme("light")}>
						<Sun /> Light
					</DropdownMenuItem>
					<DropdownMenuItem onClick={() => setTheme("dark")}>
						<Moon /> Dark
					</DropdownMenuItem>
					<DropdownMenuItem onClick={() => setTheme("system")}>
						<Monitor /> System
					</DropdownMenuItem>
				</DropdownMenuGroup>
				<DropdownMenuSeparator />
				<DropdownMenuItem variant="destructive" onClick={() => logout()}>
					<LogOut /> Logout
				</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}

export default function DashboardLayout() {
	const { pathname } = useLocation();
	const queries = useQueryClient();
	const { data, error, refetch } = useQuery({
		queryKey: ["dashboard"],
		queryFn: () => dashboardApi.overview(),
	});

	useEffect(() => {
		if (!data) return;
		live.connect();
		// Several events belong to one action, so they are loaded once.
		let timer: ReturnType<typeof setTimeout> | undefined;
		const reload = () => {
			clearTimeout(timer);
			timer = setTimeout(() => {
				void queries.invalidateQueries({ queryKey: ["dashboard"] });
				void queries.invalidateQueries({ queryKey: ["container"] });
			}, 300);
		};
		const off = [
			"deploy.done",
			"container.updated",
			"container.deleted",
			"connection.open",
			"connection.close",
		].map((type) => live.on(type, reload));
		return () => {
			clearTimeout(timer);
			for (const stop of off) stop();
		};
	}, [data, queries]);

	const dashboard = useMemo<Dashboard | null>(() => {
		if (!data) return null;
		const isAdmin = data.user.role === "admin";
		const own = data.user.project_ids ?? [];
		return {
			data,
			user: data.user,
			isAdmin,
			projects: (data.projects ?? []).filter((p) => isAdmin || own.includes(p.id)),
		};
	}, [data]);

	if (error && !data) {
		return (
			<div className="flex min-h-svh flex-col items-center justify-center gap-3">
				<p role="alert" className="text-sm">
					{error.message}
				</p>
				<Button variant="outline" onClick={() => void refetch()}>
					Try again
				</Button>
			</div>
		);
	}
	if (!dashboard) return <Loading message="Setting up your dashboard" />;
	if (dashboard.user.force_password_change) return <Navigate to="/change-password" replace />;
	// Before the page mounts, so that a member never sends a request the API refuses.
	if (!dashboard.isAdmin && isAdminPage(pathname)) return <Navigate to="/dashboard" replace />;

	return (
		<DashboardContext value={dashboard}>
			<SidebarProvider style={{ "--sidebar-width": "17rem" } as React.CSSProperties}>
				<AppSidebar />
				<SidebarInset className="min-w-0">
					<header className="flex h-14 shrink-0 items-center gap-2 border-b px-4">
						<SidebarTrigger />
						<Crumbs />
						<div className="ml-auto flex items-center gap-2">
							{dashboard.isAdmin && <UpdateDialog />}
							{dashboard.isAdmin && <NotificationBell />}
							<UserMenu user={dashboard.user} isAdmin={dashboard.isAdmin} />
						</div>
					</header>
					<div className="p-6">
						<Suspense fallback={null}>
							<Outlet />
						</Suspense>
					</div>
				</SidebarInset>
			</SidebarProvider>
		</DashboardContext>
	);
}
