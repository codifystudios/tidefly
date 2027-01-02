import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

import { LimitsNotice } from "@/components/warning.tsx";
import { TokenDialog } from "@/features/servers/token-dialog.tsx";
import { WorkerTable } from "@/features/servers/worker-table.tsx";
import { agentApi, type WorkerNode } from "@/lib/api/v1/agent/index.ts";
import { systemApi } from "@/lib/api/v1/system/index.ts";
import { live } from "@/lib/live.ts";

type Update = {
	id: string;
	status: string;
	cpu_percent?: number;
	mem_percent?: number;
	refresh?: boolean;
};

export default function Servers() {
	const queries = useQueryClient();
	const workers = useQuery({ queryKey: ["workers"], queryFn: agentApi.listWorkers });
	const tokens = useQuery({ queryKey: ["agent-tokens"], queryFn: agentApi.listTokens });
	const system = useQuery({ queryKey: ["system-info"], queryFn: () => systemApi.info() });

	useEffect(
		() =>
			live.on<Update>("worker.updated", (update) => {
				const known = queries
					.getQueryData<WorkerNode[]>(["workers"])
					?.find((w) => w.id === update.id);
				// A new status or an update changes more than the event carries.
				if (update.refresh || known?.status !== update.status) {
					void queries.invalidateQueries({ queryKey: ["workers"] });
				}
				queries.setQueryData<WorkerNode[]>(["workers"], (old) =>
					old?.map((w) =>
						w.id === update.id
							? {
									...w,
									status: update.status as WorkerNode["status"],
									cpu_percent: update.cpu_percent ?? w.cpu_percent,
									mem_percent: update.mem_percent ?? w.mem_percent,
								}
							: w
					)
				);
			}),
		[queries]
	);

	const pending = (tokens.data ?? []).filter(
		(t) => !t.used && new Date(t.expires_at) > new Date()
	).length;
	const list = workers.data ?? [];

	return (
		<div className="space-y-4">
			<div className="flex items-center justify-between">
				<h1 className="text-lg font-semibold">Servers</h1>
				<TokenDialog />
			</div>
			<LimitsNotice missing={system.data?.missing_limits} subject="The Plane" />
			{list.map((w) => (
				<LimitsNotice key={w.id} missing={w.missing_limits} subject={w.name} />
			))}
			{pending > 0 && (
				<p className="text-warning">
					{pending} registration token{pending > 1 ? "s" : ""} waiting to be used. Tokens expire
					after 24 hours.
				</p>
			)}
			{workers.error ? (
				<p className="text-destructive">{workers.error.message}</p>
			) : list.length === 0 ? (
				<p className="py-10 text-center text-muted-foreground">
					{workers.isPending ? "Loading…" : "No servers connected"}
				</p>
			) : (
				<WorkerTable workers={list} />
			)}
		</div>
	);
}
