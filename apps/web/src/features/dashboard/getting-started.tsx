import { useQuery } from "@tanstack/react-query";
import { Check, X } from "lucide-react";
import { Link } from "react-router";

import { Hint } from "@/components/hint.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card.tsx";
import { agentApi } from "@/lib/api/v1/agent/index.ts";
import { systemApi } from "@/lib/api/v1/system/index.ts";
import { useDashboard } from "@/providers/dashboard.ts";

type Step = { title: string; text: string; done: boolean; href: string; action: string };

function useSteps(): Step[] {
	const { data, isAdmin, projects } = useDashboard();
	const workers = useQuery({
		queryKey: ["workers"],
		queryFn: agentApi.listWorkers,
		enabled: isAdmin,
	});
	// The domain comes from the settings or from the configuration of the server.
	const system = useQuery({
		queryKey: ["system-info"],
		queryFn: () => systemApi.info(),
		enabled: isAdmin,
	});
	const deploy = {
		title: "Deploy a service",
		text: "Pick a template such as a database, or run any image. Tidefly keeps it running and restarts it if it stops.",
		done: (data.containers?.length ?? 0) > 0,
		href: "/dashboard/containers/templates",
		action: "Browse templates",
	};
	if (!isAdmin) return [deploy];
	return [
		{
			title: "Create a project",
			text: "A project groups services that belong together and gives them a private network. Members only see their own projects.",
			done: projects.length > 0,
			href: "/dashboard/projects/new",
			action: "New project",
		},
		deploy,
		{
			title: "Open it to the web",
			text: "Point a wildcard DNS record at this server and enter the domain under Settings. Then open a service under Access; certificates come on their own.",
			done: !!system.data?.base_domain,
			href: "/dashboard/settings",
			action: "Set the domain",
		},
		{
			title: "Add a server (optional)",
			text: "Run services on more machines. The page Servers gives you one command to run there.",
			done: (workers.data?.length ?? 0) > 0,
			href: "/dashboard/servers",
			action: "Add a server",
		},
	];
}

export function GettingStarted({ onClose }: { onClose: () => void }) {
	const steps = useSteps();
	const done = steps.filter((s) => s.done).length;
	return (
		<Card>
			<CardHeader>
				<CardTitle className="text-sm">Getting started</CardTitle>
				<p className="text-muted-foreground">
					{done} of {steps.length} done
				</p>
				<CardAction>
					<Hint text="Hide. The button “How it works” brings it back.">
						<Button variant="ghost" size="icon-sm" aria-label="Hide the guide" onClick={onClose}>
							<X />
						</Button>
					</Hint>
				</CardAction>
			</CardHeader>
			<CardContent className="grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
				{steps.map((step, i) => (
					<div
						key={step.title}
						className="flex flex-col items-center gap-2 rounded-md border p-4 text-center"
					>
						<span
							className={`flex size-6 items-center justify-center rounded-full text-xs font-medium ${step.done ? "bg-success/15 text-success" : "bg-primary/15 text-primary"}`}
						>
							{step.done ? <Check className="size-3.5" aria-label="Done" /> : i + 1}
						</span>
						<p className="text-sm font-medium">{step.title}</p>
						<p className="flex-1 text-muted-foreground">{step.text}</p>
						<Button
							variant={step.done ? "outline" : "default"}
							className="mt-1"
							nativeButton={false}
							render={<Link to={step.href} />}
						>
							{step.action}
						</Button>
					</div>
				))}
			</CardContent>
		</Card>
	);
}
