import { useMutation, useQueryClient } from "@tanstack/react-query";
import { LoaderCircle, Play, RotateCcw, Search, Square, Trash2 } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";
import { toast } from "sonner";

import {
	AlertDialog,
	AlertDialogAction,
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogFooter,
	AlertDialogHeader,
	AlertDialogTitle,
	AlertDialogTrigger,
} from "@/components/ui/alert-dialog.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card } from "@/components/ui/card.tsx";
import { Input } from "@/components/ui/input.tsx";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@/components/ui/table.tsx";
import { containerHref, containersApi } from "@/lib/api/v1/containers/index.ts";
import { servicesApi } from "@/lib/api/v1/manifest/index.ts";
import type { Container } from "@/lib/api/v1/types/index.ts";
import { hiddenNetwork, statusColor } from "@/lib/features/containers/list/status.ts";
import { formatDate } from "@/lib/format.ts";
import { current, live, useLive } from "@/lib/live.ts";
import { useDashboard } from "@/providers/dashboard.ts";

type Action = "start" | "stop" | "restart" | "delete";
type Filter = "all" | "running" | "stopped";

const working: Record<Action, string> = {
	start: "Starting…",
	stop: "Stopping…",
	restart: "Restarting…",
	delete: "Working…",
};

function Links({ to, names }: { to: string; names: string[] }) {
	if (!names.length) return <span className="text-muted-foreground">—</span>;
	return (
		<div className="flex flex-wrap gap-1">
			{names.slice(0, 2).map((name) => (
				<Badge
					key={name}
					variant="outline"
					render={<Link to={`${to}?q=${encodeURIComponent(name)}`} />}
				>
					<span className="max-w-40 truncate">{name}</span>
				</Badge>
			))}
		</div>
	);
}

export function ContainersList() {
	const { data, isAdmin } = useDashboard();
	const state = useLive();
	const queries = useQueryClient();
	const [filter, setFilter] = useState<Filter>("all");
	const [search, setSearch] = useState("");

	const action = useMutation({
		mutationFn: async ({ container, action }: { container: Container; action: Action }) => {
			const { id, worker_id } = container;
			if (action === "delete") {
				const service = container.labels?.["tidefly.service-id"];
				if (service) await servicesApi.delete(service);
				return;
			}
			await containersApi[action](id, worker_id);
		},
		onSuccess: (_, v) => {
			if (v.action === "delete") live.remove(v.container.id);
		},
		onError: (error) => toast.error(error.message),
		onSettled: () => queries.invalidateQueries({ queryKey: ["dashboard"] }),
	});

	const all = current(data.containers ?? [], state);
	const running = all.filter((c) => c.status === "running").length;
	const needle = search.toLowerCase();
	const shown = all.filter(
		(c) =>
			(filter === "all" || (filter === "running") === (c.status === "running")) &&
			(c.name.toLowerCase().includes(needle) || c.image.toLowerCase().includes(needle))
	);
	// Only a service can be deleted: the plane has no way to remove a container alone.
	const canDelete = (c: Container) =>
		!!c.labels?.["tidefly.service-id"] &&
		(isAdmin || !!c.labels["tidefly.project"] || !!c.labels["tidefly.service"]);

	return (
		<div className="space-y-4">
			{!!data.unreachable_servers?.length && (
				<p className="text-sm text-warning">
					Not reachable, their containers are missing: {data.unreachable_servers.join(", ")}
				</p>
			)}
			<div className="flex flex-wrap items-center gap-3">
				<div className="relative w-full max-w-xs">
					<Search className="absolute top-1/2 left-2.5 size-3.5 -translate-y-1/2 text-muted-foreground" />
					<Input
						className="pl-8"
						placeholder="Search containers..."
						value={search}
						onChange={(e) => setSearch(e.target.value)}
					/>
				</div>
				<div className="flex gap-1">
					{(["all", "running", "stopped"] as const).map((f) => (
						<Button
							key={f}
							variant={filter === f ? "default" : "outline"}
							aria-pressed={filter === f}
							onClick={() => setFilter(f)}
						>
							{f.charAt(0).toUpperCase() + f.slice(1)}
							{f === "all" && <span className="opacity-60">{all.length}</span>}
							{f === "running" && <span className="opacity-60">{running}</span>}
						</Button>
					))}
				</div>
			</div>

			<Card className="py-0">
				<Table>
					<TableHeader>
						<TableRow>
							<TableHead>Name</TableHead>
							<TableHead className="hidden sm:table-cell">Image</TableHead>
							<TableHead className="hidden lg:table-cell">Volumes</TableHead>
							<TableHead className="hidden lg:table-cell">Networks</TableHead>
							<TableHead className="hidden xl:table-cell">Created</TableHead>
							<TableHead className="text-right">Actions</TableHead>
						</TableRow>
					</TableHeader>
					<TableBody>
						{shown.length === 0 && (
							<TableRow>
								<TableCell colSpan={6} className="py-10 text-center text-muted-foreground">
									{all.length ? "No containers match your filter" : "No containers yet"}
								</TableCell>
							</TableRow>
						)}
						{shown.map((c) => {
							const pending =
								action.isPending && action.variables.container.id === c.id
									? action.variables.action
									: null;
							const run = (a: Action) => action.mutate({ container: c, action: a });
							const button = (a: Action, label: string, Icon: typeof Play) => (
								<Button
									variant="ghost"
									size="icon-sm"
									aria-label={`${label} ${c.name}`}
									disabled={pending !== null}
									onClick={() => run(a)}
								>
									{pending === a ? <LoaderCircle className="animate-spin" /> : <Icon />}
								</Button>
							);
							return (
								<TableRow key={c.id}>
									<TableCell>
										<div className="flex items-center gap-2">
											<span
												className={`size-2 shrink-0 rounded-full bg-current ${statusColor[c.status]}`}
											/>
											<div className="max-w-36 min-w-0 truncate sm:max-w-none">
												<Link
													to={containerHref(c)}
													className="block truncate font-medium hover:underline"
												>
													{c.name}
												</Link>
												<span className="text-muted-foreground">
													{pending
														? working[pending]
														: [
																c.status,
																c.worker_name && `on ${c.worker_name}`,
																...(c.ports ?? [])
																	.filter((p) => p.host_port)
																	.slice(0, 2)
																	.map((p) => `${p.host_port}:${p.container_port}`),
															]
																.filter(Boolean)
																.join(" · ")}
												</span>
											</div>
										</div>
									</TableCell>
									<TableCell className="hidden max-w-56 truncate font-mono sm:table-cell">
										{c.image}
									</TableCell>
									<TableCell className="hidden lg:table-cell">
										<Links to="/dashboard/volumes" names={(c.mounts ?? []).map((m) => m.source)} />
									</TableCell>
									<TableCell className="hidden lg:table-cell">
										<Links
											to="/dashboard/networks"
											names={(c.networks ?? []).filter((n) => !hiddenNetwork(n))}
										/>
									</TableCell>
									<TableCell className="hidden text-muted-foreground xl:table-cell">
										{formatDate(c.created)}
									</TableCell>
									<TableCell>
										<div className="flex justify-end gap-0.5">
											{c.status === "running" || pending === "stop" || pending === "restart" ? (
												<>
													{button("stop", "Stop", Square)}
													{button("restart", "Restart", RotateCcw)}
												</>
											) : (
												button("start", "Start", Play)
											)}
											{canDelete(c) && (
												<AlertDialog>
													<AlertDialogTrigger
														render={
															<Button
																variant="ghost"
																size="icon-sm"
																className="text-destructive"
																aria-label={`Delete ${c.name}`}
																disabled={pending !== null}
															/>
														}
													>
														<Trash2 />
													</AlertDialogTrigger>
													<AlertDialogContent>
														<AlertDialogHeader>
															<AlertDialogTitle>Delete "{c.name}"?</AlertDialogTitle>
															<AlertDialogDescription>
																This will permanently remove the container. Any data not stored in a
																volume will be lost.
															</AlertDialogDescription>
														</AlertDialogHeader>
														<AlertDialogFooter>
															<AlertDialogCancel>Cancel</AlertDialogCancel>
															<AlertDialogAction
																variant="destructive"
																onClick={() => run("delete")}
															>
																Delete
															</AlertDialogAction>
														</AlertDialogFooter>
													</AlertDialogContent>
												</AlertDialog>
											)}
										</div>
									</TableCell>
								</TableRow>
							);
						})}
					</TableBody>
				</Table>
			</Card>
		</div>
	);
}
