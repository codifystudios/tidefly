import { useMutation, useQueryClient } from "@tanstack/react-query";
import { CircleHelp, Database, Plus } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";
import { toast } from "sonner";

import { Hint } from "@/components/hint.tsx";
import { Button } from "@/components/ui/button.tsx";
import { ContainerPanel } from "@/features/dashboard/container-panel.tsx";
import { GettingStarted } from "@/features/dashboard/getting-started.tsx";
import { RecentActivity } from "@/features/dashboard/recent-activity.tsx";
import { ResourcePanel } from "@/features/dashboard/resource-panel.tsx";
import { StatCards } from "@/features/dashboard/stat-cards.tsx";
import { containersApi } from "@/lib/api/v1/containers/index.ts";
import { current, useLive } from "@/lib/live.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export default function Overview() {
	const { data } = useDashboard();
	const state = useLive();
	const queries = useQueryClient();
	const containers = current(data.containers ?? [], state);
	const [guide, setGuide] = useState(() => localStorage.getItem("guide") !== "hidden");
	const showGuide = (show: boolean) => {
		localStorage.setItem("guide", show ? "shown" : "hidden");
		setGuide(show);
	};

	const action = useMutation({
		mutationFn: (v: { id: string; action: "start" | "stop"; worker?: string }) =>
			v.action === "start"
				? containersApi.start(v.id, v.worker)
				: containersApi.stop(v.id, v.worker),
		onError: (error) => toast.error(error.message),
		onSettled: () => queries.invalidateQueries({ queryKey: ["dashboard"] }),
	});

	return (
		<div className="space-y-5">
			<div className="flex flex-wrap items-center justify-between gap-3">
				<div>
					<h1 className="text-lg font-semibold">Dashboard</h1>
					<p className="text-muted-foreground">
						Welcome back{data.user.name ? `, ${data.user.name.split(" ")[0]}` : ""}. This is what
						runs right now.
					</p>
				</div>
				<div className="flex gap-2">
					<Button variant="outline" onClick={() => showGuide(!guide)} aria-expanded={guide}>
						<CircleHelp /> How it works
					</Button>
					<Hint text="Databases and apps, ready with a few fields">
						<Button
							variant="outline"
							nativeButton={false}
							render={<Link to="/dashboard/containers/templates" />}
						>
							<Database /> Deploy Service
						</Button>
					</Hint>
					<Hint text="Any image, with your own settings">
						<Button nativeButton={false} render={<Link to="/dashboard/containers/new" />}>
							<Plus /> Run Container
						</Button>
					</Hint>
				</div>
			</div>
			{guide && <GettingStarted onClose={() => showGuide(false)} />}
			<StatCards
				containers={containers}
				images={data.images?.length ?? 0}
				volumes={data.volumes?.length ?? 0}
				networks={data.networks?.length ?? 0}
			/>
			<div className="grid items-start gap-5 lg:grid-cols-3">
				<div className="space-y-5 lg:col-span-2">
					<ContainerPanel
						containers={containers}
						pendingId={action.isPending ? action.variables.id : undefined}
						onAction={(id, a, worker) => action.mutate({ id, action: a, worker })}
					/>
					<RecentActivity notifications={data.notifications ?? []} />
				</div>
				<ResourcePanel metrics={state.metrics} />
			</div>
		</div>
	);
}
