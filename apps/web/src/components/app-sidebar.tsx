import {
	Activity,
	Box,
	ChevronsUpDown,
	Container,
	Database,
	DatabaseBackup,
	Folder,
	GitBranch,
	Image,
	LayoutDashboard,
	Network,
	Plus,
	Server,
	Settings,
	Users,
	Zap,
} from "lucide-react";
import { Link, useLocation, useNavigate } from "react-router";

import {
	DropdownMenu,
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuSeparator,
	DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu.tsx";
import {
	Sidebar,
	SidebarContent,
	SidebarFooter,
	SidebarGroup,
	SidebarGroupLabel,
	SidebarHeader,
	SidebarMenu,
	SidebarMenuButton,
	SidebarMenuItem,
	SidebarRail,
} from "@/components/ui/sidebar.tsx";
import mascot from "@/lib/assets/tidefly_mascot_icon.svg";
import { useDashboard } from "@/providers/dashboard.ts";

const groups = [
	{
		label: "Overview",
		items: [{ title: "Dashboard", href: "/dashboard", icon: LayoutDashboard }],
	},
	{
		label: "Source",
		items: [
			{ title: "Git Integrations", href: "/dashboard/git", icon: GitBranch },
			{ title: "Webhooks", href: "/dashboard/webhooks", icon: Zap },
		],
	},
	{
		label: "Resources",
		items: [
			{ title: "Containers", href: "/dashboard/containers", icon: Container },
			{ title: "Templates", href: "/dashboard/containers/templates", icon: Database },
			{ title: "Images", href: "/dashboard/images", icon: Image },
			{ title: "Volumes", href: "/dashboard/volumes", icon: Box },
			{ title: "Networks", href: "/dashboard/networks", icon: Network },
		],
	},
	{
		label: "Observability",
		items: [{ title: "Monitoring", href: "/dashboard/monitoring", icon: Activity }],
	},
];

const adminGroups = [
	{
		label: "Infrastructure",
		items: [{ title: "Servers", href: "/dashboard/servers", icon: Server }],
	},
	{
		label: "Administration",
		items: [
			{ title: "Backups", href: "/dashboard/backups", icon: DatabaseBackup },
			{ title: "Users", href: "/dashboard/users", icon: Users },
			{ title: "Settings", href: "/dashboard/settings", icon: Settings },
		],
	},
];

function isActive(path: string, href: string) {
	if (href === "/dashboard") return path === href;
	if (href === "/dashboard/containers" && path.startsWith(`${href}/templates`)) return false;
	return path.startsWith(href);
}

export function AppSidebar() {
	const { pathname } = useLocation();
	const navigate = useNavigate();
	const { data, isAdmin, projects } = useDashboard();
	const opened = pathname.match(/^\/dashboard\/projects\/([^/]+)/)?.[1];
	const project = projects.find((p) => p.id === opened) ?? projects[0];
	const name = data.settings?.instance_name || "Tidefly";

	return (
		<Sidebar collapsible="icon">
			<SidebarHeader>
				<SidebarMenu>
					<SidebarMenuItem>
						<SidebarMenuButton
							size="lg"
							tooltip={name}
							className="justify-center"
							render={<Link to="/dashboard" aria-label={name} />}
						>
							<img src={mascot} alt="" className="size-8 shrink-0 rounded-md" />
							<span className="truncate text-lg font-bold text-sidebar-foreground group-data-[collapsible=icon]:hidden">
								{name}
							</span>
						</SidebarMenuButton>
					</SidebarMenuItem>
				</SidebarMenu>
			</SidebarHeader>

			<SidebarContent>
				<SidebarGroup>
					<SidebarGroupLabel>Project</SidebarGroupLabel>
					<SidebarMenu>
						<SidebarMenuItem>
							{project ? (
								<DropdownMenu>
									<DropdownMenuTrigger render={<SidebarMenuButton tooltip={project.name} />}>
										<span
											className="size-2 shrink-0 rounded-full group-data-[collapsible=icon]:mx-1"
											style={{ background: project.color }}
										/>
										<span className="truncate font-medium">{project.name}</span>
										<ChevronsUpDown className="ml-auto opacity-50" />
									</DropdownMenuTrigger>
									<DropdownMenuContent className="w-60" align="start">
										{projects.map((p) => (
											<DropdownMenuItem
												key={p.id}
												onClick={() => void navigate(`/dashboard/projects/${p.id}`)}
											>
												<span
													className="size-2 shrink-0 rounded-full"
													style={{ background: p.color }}
												/>
												<span className="flex-1 truncate">{p.name}</span>
											</DropdownMenuItem>
										))}
										{isAdmin && (
											<>
												<DropdownMenuSeparator />
												<DropdownMenuItem onClick={() => void navigate("/dashboard/projects/new")}>
													<Plus /> New Project
												</DropdownMenuItem>
												<DropdownMenuItem onClick={() => void navigate("/dashboard/projects")}>
													<Folder /> All Projects
												</DropdownMenuItem>
											</>
										)}
									</DropdownMenuContent>
								</DropdownMenu>
							) : isAdmin ? (
								<SidebarMenuButton
									tooltip="New project"
									render={<Link to="/dashboard/projects/new" />}
								>
									<Plus /> <span>New project</span>
								</SidebarMenuButton>
							) : (
								<p className="px-2 py-1 text-xs text-muted-foreground group-data-[collapsible=icon]:hidden">
									No projects assigned
								</p>
							)}
						</SidebarMenuItem>
					</SidebarMenu>
				</SidebarGroup>

				{[...groups, ...(isAdmin ? adminGroups : [])].map((group) => (
					<SidebarGroup key={group.label}>
						<SidebarGroupLabel>{group.label}</SidebarGroupLabel>
						<SidebarMenu>
							{group.items.map((item) => (
								<SidebarMenuItem key={item.href}>
									<SidebarMenuButton
										isActive={isActive(pathname, item.href)}
										tooltip={item.title}
										render={<Link to={item.href} />}
									>
										<item.icon />
										<span>{item.title}</span>
									</SidebarMenuButton>
								</SidebarMenuItem>
							))}
						</SidebarMenu>
					</SidebarGroup>
				))}
			</SidebarContent>

			<SidebarFooter>
				<p className="text-center font-mono text-xs text-muted-foreground group-data-[collapsible=icon]:hidden">
					{data.system_info?.tidefly_version ?? "dev"}
				</p>
			</SidebarFooter>

			<SidebarRail />
		</Sidebar>
	);
}
