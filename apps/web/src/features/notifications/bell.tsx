import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Bell, Check, CheckCheck, Trash2, X } from "lucide-react";
import { useEffect, useState } from "react";
import { Link } from "react-router";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover.tsx";
import { notificationsApi } from "@/lib/api/v1/notifications/index.ts";
import type { DashboardOverview } from "@/lib/api/v1/types/dashboard.ts";
import type { Notification } from "@/lib/api/v1/types/notifications.ts";
import { formatDateTime } from "@/lib/format.ts";
import { live } from "@/lib/live.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export function NotificationBell() {
	const { data } = useDashboard();
	const queries = useQueryClient();
	const [open, setOpen] = useState(false);
	const unread = (data.notifications ?? []).filter((n) => !n.acknowledged_at);
	const refresh = () => queries.invalidateQueries({ queryKey: ["dashboard"] });

	useEffect(
		() =>
			// Not refetched: a flood of errors would keep the overview from ever loading.
			live.on<Notification>("notification.created", (created) =>
				queries.setQueryData<DashboardOverview>(
					["dashboard"],
					(old) =>
						old && {
							...old,
							notifications: [
								created,
								...(old.notifications ?? []).filter((n) => n.id !== created.id),
							],
						}
				)
			),
		[queries]
	);

	const change = useMutation({
		mutationFn: (run: () => Promise<unknown>) => run(),
		onSuccess: refresh,
		onError: (error) => toast.error(error.message),
	});
	const ids = unread.map((n) => n.id);

	return (
		<Popover open={open} onOpenChange={setOpen}>
			<PopoverTrigger
				render={
					<Button
						variant="ghost"
						size="icon"
						className="relative rounded-full"
						aria-label="Notifications"
					/>
				}
			>
				<Bell />
				{unread.length > 0 && (
					<span className="absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-destructive px-1 text-[10px] font-bold text-destructive-foreground">
						{unread.length > 99 ? "99+" : unread.length}
					</span>
				)}
			</PopoverTrigger>
			<PopoverContent align="end" className="w-96">
				<div className="flex items-center justify-between">
					<p className="font-medium">Notifications</p>
					<div className="flex gap-1">
						{unread.length > 0 && (
							<Button
								variant="ghost"
								size="xs"
								onClick={() => change.mutate(() => notificationsApi.acknowledgeAll(ids))}
							>
								<CheckCheck /> All done
							</Button>
						)}
						<Button
							variant="ghost"
							size="xs"
							onClick={() =>
								change.mutate(async () => {
									await notificationsApi.acknowledgeAll(ids);
									await notificationsApi.clearAcknowledged();
								})
							}
						>
							<Trash2 /> Clear
						</Button>
					</div>
				</div>
				<div className="max-h-96 overflow-y-auto">
					{unread.length === 0 && (
						<p className="py-8 text-center text-muted-foreground">All clear</p>
					)}
					{unread.map((n) => (
						<div key={n.id} className="flex gap-2 border-b py-2 last:border-0">
							<Link
								className="min-w-0 flex-1 space-y-1"
								to={
									n.container_id
										? `/dashboard/containers/${n.container_id}?tab=logs`
										: "/dashboard/containers"
								}
								onClick={() => setOpen(false)}
							>
								<span className="flex items-center gap-2">
									<Badge variant={n.severity === "INFO" ? "secondary" : "destructive"}>
										{n.severity}
									</Badge>
									<span className="truncate font-mono text-muted-foreground">
										{n.container_name}
									</span>
									{n.occurrence_count > 1 && <span className="ml-auto">×{n.occurrence_count}</span>}
								</span>
								<span className="line-clamp-2">{n.message}</span>
								<span className="block text-muted-foreground">{formatDateTime(n.updated_at)}</span>
							</Link>
							<Button
								variant="ghost"
								size="icon-sm"
								aria-label="Mark as done"
								onClick={() => change.mutate(() => notificationsApi.acknowledge(n.id))}
							>
								<Check />
							</Button>
							<Button
								variant="ghost"
								size="icon-sm"
								aria-label="Delete notification"
								onClick={() => change.mutate(() => notificationsApi.delete(n.id))}
							>
								<X />
							</Button>
						</div>
					))}
				</div>
			</PopoverContent>
		</Popover>
	);
}
