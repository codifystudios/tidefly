import { useLogout } from "@refinedev/core";
import { Check, LogOut, Monitor, Moon, Sun, UserIcon } from "lucide-react";
import { useState } from "react";
import { useNavigate } from "react-router";

import { Avatar, AvatarFallback } from "@/components/ui/avatar.tsx";
import { Badge } from "@/components/ui/badge.tsx";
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
import { currentTheme, setTheme, type Theme } from "@/lib/theme.ts";
import type { Dashboard } from "@/providers/dashboard.ts";

const themes: { value: Theme; label: string; icon: typeof Sun }[] = [
	{ value: "light", label: "Light", icon: Sun },
	{ value: "dark", label: "Dark", icon: Moon },
	{ value: "system", label: "System", icon: Monitor },
];

export function UserMenu({ user, isAdmin }: Pick<Dashboard, "user" | "isAdmin">) {
	const navigate = useNavigate();
	const { mutate: logout } = useLogout();
	const [theme, setChosen] = useState(currentTheme);
	const initials = (user.name || user.email || "U")
		.split(" ")
		.map((part) => part[0])
		.join("")
		.toUpperCase()
		.slice(0, 2);
	const avatar = (size: string) => (
		<Avatar className={size}>
			<AvatarFallback className="bg-primary/15 text-xs font-medium text-primary">
				{initials}
			</AvatarFallback>
		</Avatar>
	);

	return (
		<DropdownMenu>
			<DropdownMenuTrigger
				render={
					<Button variant="ghost" size="icon" className="rounded-full" aria-label="Account menu" />
				}
			>
				{avatar("size-7")}
			</DropdownMenuTrigger>
			<DropdownMenuContent align="end" className="w-64">
				<div className="flex items-center gap-3 px-2 py-2">
					{avatar("size-10")}
					<div className="min-w-0">
						<p className="truncate text-sm font-medium">{user.name}</p>
						<p className="truncate text-xs text-muted-foreground">{user.email}</p>
						<Badge variant="secondary" className="mt-1 capitalize">
							{user.role}
						</Badge>
					</div>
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
					{themes.map(({ value, label, icon: Icon }) => (
						<DropdownMenuItem
							key={value}
							closeOnClick={false}
							onClick={() => {
								setTheme(value);
								setChosen(value);
							}}
						>
							<Icon /> {label}
							{theme === value && <Check className="ml-auto text-primary" />}
						</DropdownMenuItem>
					))}
				</DropdownMenuGroup>
				<DropdownMenuSeparator />
				<DropdownMenuItem variant="destructive" onClick={() => logout()}>
					<LogOut /> Logout
				</DropdownMenuItem>
			</DropdownMenuContent>
		</DropdownMenu>
	);
}
