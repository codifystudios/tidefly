import { createMutation, useQueryClient } from "@tanstack/svelte-query";

import { containersApi } from "#lib/api/v1/containers/index.ts";
import type { DashboardOverview } from "#lib/api/v1/types/dashboard.js";
import type { ContainerStatus } from "#lib/api/v1/types/index.ts";

export function createActionMutation() {
	const qc = useQueryClient();
	return createMutation(() => ({
		mutationFn: ({
			id,
			action,
			worker,
		}: {
			id: string;
			action: "start" | "stop";
			worker?: string;
		}) => (action === "start" ? containersApi.start(id, worker) : containersApi.stop(id, worker)),
		onMutate: async ({ id, action }) => {
			await qc.cancelQueries({ queryKey: ["dashboard"] });
			const previous = qc.getQueryData<DashboardOverview>(["dashboard"]);
			const status: ContainerStatus = action === "start" ? "running" : "exited";
			qc.setQueryData<DashboardOverview>(["dashboard"], (old) =>
				old
					? {
							...old,
							containers: (old.containers ?? []).map((c) => (c.id === id ? { ...c, status } : c)),
						}
					: old
			);
			return { previous };
		},
		onError: (_err, _vars, ctx: { previous: DashboardOverview | undefined } | undefined) => {
			if (ctx?.previous) qc.setQueryData(["dashboard"], ctx.previous);
		},
		onSettled: () => {
			void qc.invalidateQueries({ queryKey: ["dashboard"] });
		},
	}));
}
