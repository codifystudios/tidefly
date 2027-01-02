import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Play, RotateCcw, Square, Trash2 } from "lucide-react";
import { lazy, Suspense } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { toast } from "sonner";

import { Confirm } from "@/components/confirm.tsx";
import { Detail, Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card, CardContent } from "@/components/ui/card.tsx";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs.tsx";
import { Exposure } from "@/features/containers/exposure.tsx";
import { Logs } from "@/features/containers/logs.tsx";
import { ContainerLimits } from "@/features/containers/resource-limits.tsx";
import { Stats } from "@/features/containers/stats.tsx";
import { Variables } from "@/features/containers/variables.tsx";
import { containersApi } from "@/lib/api/v1/containers/index.ts";
import { servicesApi } from "@/lib/api/v1/manifest/index.ts";
import type { ContainerDetails } from "@/lib/api/v1/types/index.ts";
import { statusColor } from "@/lib/features/containers/list/status.ts";
import { formatDateTime } from "@/lib/format.ts";
import { useDashboard } from "@/providers/dashboard.ts";

// xterm is large and only this tab needs it.
const ContainerTerminal = lazy(() => import("@/features/containers/terminal.tsx"));

export default function Container() {
	const { id = "" } = useParams();
	const [search] = useSearchParams();
	const worker = search.get("worker") ?? undefined;
	const query = useQuery({
		queryKey: ["container", id, worker],
		queryFn: () => containersApi.get(id, worker),
		staleTime: 0,
	});

	if (query.error) {
		return (
			<p role="alert" className="text-destructive">
				{query.error.message}
			</p>
		);
	}
	if (!query.data) return <p className="text-muted-foreground">Loading…</p>;
	return <View key={id} id={id} worker={worker} container={query.data} />;
}

type Props = { id: string; worker?: string; container: ContainerDetails };

function View({ id, worker, container }: Props) {
	const { isAdmin } = useDashboard();
	const navigate = useNavigate();
	const queries = useQueryClient();
	const [search, setSearch] = useSearchParams();

	const serviceId = container.labels?.["tidefly.service-id"];
	// Only a service can be deleted: the plane has no way to remove a container alone.
	const canDelete =
		!!serviceId &&
		(isAdmin || !!container.labels?.["tidefly.project"] || !!container.labels?.["tidefly.service"]);
	// Only containers of a service have variables that can be changed.
	const tabs = [
		"overview",
		"logs",
		"stats",
		"resources",
		...(serviceId ? ["variables", "access"] : []),
		"terminal",
	];
	const asked = search.get("tab") ?? "";
	const tab = tabs.includes(asked) ? asked : "overview";

	const action = useMutation({
		mutationFn: async (a: "start" | "stop" | "restart" | "delete") => {
			if (a !== "delete") await containersApi[a](id, worker);
			else if (serviceId) await servicesApi.delete(serviceId);
		},
		onSuccess: async (_, a) => {
			void queries.invalidateQueries({ queryKey: ["dashboard"] });
			if (a === "delete") return navigate("/dashboard/containers");
			await queries.invalidateQueries({ queryKey: ["container", id, worker] });
		},
		onError: (error) => toast.error(error.message),
	});

	return (
		<div className="space-y-4">
			<Card>
				<CardContent className="flex flex-wrap items-center justify-between gap-4">
					<div className="flex items-center gap-3">
						<span className={`size-2.5 rounded-full bg-current ${statusColor[container.status]}`} />
						<div>
							<h1 className="text-sm font-semibold">{container.name}</h1>
							<p className="font-mono break-all text-muted-foreground">
								{container.id} · {container.image}
								{container.worker_name && ` · on ${container.worker_name}`}
							</p>
						</div>
					</div>
					<div className="flex flex-wrap gap-2">
						{container.status === "running" ||
						(action.isPending &&
							(action.variables === "stop" || action.variables === "restart")) ? (
							<>
								<Button
									variant="outline"
									disabled={action.isPending}
									onClick={() => action.mutate("stop")}
								>
									<Square /> Stop
								</Button>
								<Button
									variant="outline"
									disabled={action.isPending}
									onClick={() => action.mutate("restart")}
								>
									<RotateCcw /> Restart
								</Button>
							</>
						) : (
							<Button
								variant="outline"
								disabled={action.isPending}
								onClick={() => action.mutate("start")}
							>
								<Play /> Start
							</Button>
						)}
						{canDelete && (
							<Confirm
								trigger={
									<Button variant="destructive" disabled={action.isPending}>
										<Trash2 /> Delete
									</Button>
								}
								title={`Delete "${container.name}"?`}
								description="This will permanently remove the container. Any data not stored in a volume will be lost."
								onConfirm={() => action.mutate("delete")}
							/>
						)}
					</div>
				</CardContent>
			</Card>

			<Tabs
				value={tab}
				onValueChange={(value) =>
					setSearch(
						(old) => {
							old.set("tab", String(value));
							return old;
						},
						{ replace: true }
					)
				}
			>
				<TabsList variant="line">
					{tabs.map((t) => (
						<TabsTrigger key={t} value={t}>
							{t.charAt(0).toUpperCase() + t.slice(1)}
						</TabsTrigger>
					))}
				</TabsList>
				<TabsContent value="overview">
					<Overview container={container} />
				</TabsContent>
				<TabsContent value="logs">
					<Logs
						containerId={container.id}
						containerName={container.name}
						status={container.status}
						worker={worker}
					/>
				</TabsContent>
				<TabsContent value="stats">
					<Stats containerId={container.id} status={container.status} worker={worker} />
				</TabsContent>
				<TabsContent value="resources">
					<Panel title="Resource Limits" className="mx-auto max-w-2xl">
						{container.status !== "running" && (
							<p className="text-warning">Container stopped — limits apply on next start</p>
						)}
						<ContainerLimits containerId={container.id} worker={worker} />
					</Panel>
				</TabsContent>
				{serviceId && (
					<>
						<TabsContent value="variables">
							<Variables serviceId={serviceId} />
						</TabsContent>
						<TabsContent value="access">
							<Exposure serviceId={serviceId} />
						</TabsContent>
					</>
				)}
				<TabsContent value="terminal">
					<Suspense fallback={<p className="text-muted-foreground">Loading…</p>}>
						<ContainerTerminal
							containerId={container.id}
							status={container.status}
							worker={worker}
						/>
					</Suspense>
				</TabsContent>
			</Tabs>
		</div>
	);
}

function Overview({ container }: { container: ContainerDetails }) {
	const ports = container.ports ?? [];
	const mounts = container.mounts ?? [];
	const networks = container.networks ?? [];
	const env = container.env ?? [];
	return (
		<div className="grid items-start gap-4 lg:grid-cols-2">
			<Panel title="Details">
				<Detail label="Status">{container.status}</Detail>
				<Detail label="Image">{container.image}</Detail>
				{container.command && <Detail label="Command">{container.command}</Detail>}
				<Detail label="Created">{formatDateTime(container.created)}</Detail>
				{container.restart_policy && <Detail label="Restart">{container.restart_policy}</Detail>}
			</Panel>
			<Panel title="Ports">
				{ports.length === 0 && <p className="text-muted-foreground">No ports exposed</p>}
				{ports.map((p) => (
					<Detail
						key={`${p.container_port}/${p.protocol}/${p.host_ip}`}
						label={`${p.container_port}/${p.protocol}`}
					>
						→ {p.host_ip || "0.0.0.0"}:{p.host_port}
					</Detail>
				))}
			</Panel>
			{mounts.length > 0 && (
				<Panel title="Volumes">
					{mounts.map((m) => (
						<div key={`${m.source}:${m.destination}`} className="flex gap-2 font-mono">
							<Link
								className="truncate text-primary hover:underline"
								to={`/dashboard/volumes?q=${encodeURIComponent(m.source)}`}
							>
								{m.source}
							</Link>
							<span className="truncate text-muted-foreground">→ {m.destination}</span>
							{!m.rw && <span className="ml-auto text-warning">ro</span>}
						</div>
					))}
				</Panel>
			)}
			{networks.length > 0 && (
				<Panel title="Networks">
					{networks.map((n) => (
						<Link
							key={n}
							className="block font-mono text-primary hover:underline"
							to={`/dashboard/networks?q=${encodeURIComponent(n)}`}
						>
							{n}
						</Link>
					))}
				</Panel>
			)}
			{env.length > 0 && (
				<Panel title="Environment" className="lg:col-span-2">
					<div className="max-h-48 space-y-1 overflow-y-auto font-mono">
						{env.map((entry) => {
							const [key, ...rest] = entry.split("=");
							return (
								<div key={entry} className="flex gap-4">
									<span className="shrink-0 text-primary">{key}</span>
									<span className="truncate text-muted-foreground">{rest.join("=")}</span>
								</div>
							);
						})}
					</div>
				</Panel>
			)}
		</div>
	);
}
