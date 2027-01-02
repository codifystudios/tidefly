import { useMutation, useQueryClient } from "@tanstack/react-query";
import { CircleArrowUp, Terminal, Trash2, X } from "lucide-react";
import { Link } from "react-router";
import { toast } from "sonner";

import { Confirm } from "@/components/confirm.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card } from "@/components/ui/card.tsx";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@/components/ui/table.tsx";
import { agentApi, type WorkerNode } from "@/lib/api/v1/agent/index.ts";

const states: Record<string, { label: string; color: string }> = {
	connected: { label: "Connected", color: "text-success" },
	pending: { label: "Pending", color: "text-warning" },
	disconnected: { label: "Offline", color: "text-muted-foreground" },
	revoked: { label: "Revoked", color: "text-destructive" },
};

function ago(value: string | null | undefined) {
	if (!value) return "never";
	const minutes = Math.floor((Date.now() - new Date(value).getTime()) / 60_000);
	if (minutes < 1) return "just now";
	if (minutes < 60) return `${minutes}m ago`;
	const hours = Math.floor(minutes / 60);
	return hours < 24 ? `${hours}h ago` : `${Math.floor(hours / 24)}d ago`;
}

function Usage({ worker, value }: { worker: WorkerNode; value: number }) {
	if (worker.status !== "connected") return <span className="text-muted-foreground">—</span>;
	const color = value >= 90 ? "text-destructive" : value >= 70 ? "text-warning" : "";
	return <span className={`tabular-nums ${color}`}>{value.toFixed(1)}%</span>;
}

export function WorkerTable({ workers }: { workers: WorkerNode[] }) {
	const queries = useQueryClient();
	const change = useMutation({
		mutationFn: (run: () => Promise<unknown>) => run(),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["workers"] }),
		onError: (error) => toast.error(error.message),
	});

	return (
		<Card className="py-0">
			<Table>
				<TableHeader>
					<TableRow>
						<TableHead>Server</TableHead>
						<TableHead>Status</TableHead>
						<TableHead>CPU</TableHead>
						<TableHead>Memory</TableHead>
						<TableHead className="hidden sm:table-cell">Last seen</TableHead>
						<TableHead />
					</TableRow>
				</TableHeader>
				<TableBody>
					{workers.map((worker) => {
						const state = states[worker.status] ?? { label: worker.status, color: "" };
						return (
							<TableRow key={worker.id} className={worker.status === "revoked" ? "opacity-60" : ""}>
								<TableCell>
									<p className="max-w-64 truncate font-medium" title={worker.name}>
										{worker.name}
									</p>
									<p className="flex gap-2 text-muted-foreground">
										{worker.last_seen_ip && (
											<span className="font-mono">{worker.last_seen_ip}</span>
										)}
										{worker.os && worker.arch && (
											<span>
												{worker.os}/{worker.arch}
											</span>
										)}
										{worker.runtime_type && (
											<Badge variant="secondary">{worker.runtime_type}</Badge>
										)}
										{worker.agent_version && <span>v{worker.agent_version.replace(/^v/, "")}</span>}
										{worker.updating && <span className="text-warning">Updating…</span>}
									</p>
									{worker.update_error && !worker.updating && (
										<p className="max-w-md whitespace-normal text-destructive">
											{worker.update_error}
										</p>
									)}
								</TableCell>
								<TableCell className={state.color}>{state.label}</TableCell>
								<TableCell>
									<Usage worker={worker} value={worker.cpu_percent} />
								</TableCell>
								<TableCell>
									<Usage worker={worker} value={worker.mem_percent} />
								</TableCell>
								<TableCell className="hidden sm:table-cell">{ago(worker.last_seen_at)}</TableCell>
								<TableCell className="text-right">
									{worker.status === "connected" && worker.update_available && !worker.updating && (
										<Confirm
											trigger={
												<Button variant="ghost" size="icon-sm" aria-label={`Update ${worker.name}`}>
													<CircleArrowUp />
												</Button>
											}
											title="Update Agent"
											description={`Bring the agent on ${worker.name} to the version of the Plane? Connections to its services are interrupted while it restarts.`}
											action="Update"
											onConfirm={() => change.mutate(() => agentApi.updateWorker(worker.id))}
										/>
									)}
									{worker.status === "connected" && (
										<Button
											variant="ghost"
											size="icon-sm"
											aria-label={`Logs of ${worker.name}`}
											nativeButton={false}
											render={<Link to={`/dashboard/servers/${worker.id}/logs`} />}
										>
											<Terminal />
										</Button>
									)}
									{worker.status === "revoked" ? (
										<Confirm
											trigger={
												<Button variant="ghost" size="icon-sm" aria-label={`Delete ${worker.name}`}>
													<X />
												</Button>
											}
											title="Delete Server"
											description={`Permanently remove ${worker.name} from the list? Its certificate is already revoked.`}
											onConfirm={() => change.mutate(() => agentApi.deleteWorker(worker.id))}
										/>
									) : (
										<Confirm
											trigger={
												<Button variant="ghost" size="icon-sm" aria-label={`Revoke ${worker.name}`}>
													<Trash2 />
												</Button>
											}
											title="Revoke Server"
											description={`Revoke ${worker.name}? The agent is disconnected and its certificate invalidated at once.`}
											action="Revoke"
											onConfirm={() => change.mutate(() => agentApi.revokeWorker(worker.id))}
										/>
									)}
								</TableCell>
							</TableRow>
						);
					})}
				</TableBody>
			</Table>
		</Card>
	);
}
