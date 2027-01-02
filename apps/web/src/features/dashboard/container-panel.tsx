import { ChevronRight, Play, Square } from "lucide-react";
import { Link } from "react-router";

import { Hint } from "@/components/hint.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card.tsx";
import { containerHref } from "@/lib/api/v1/containers/index.ts";
import type { Container } from "@/lib/api/v1/types/index.ts";
import { statusColor } from "@/lib/features/containers/list/status.ts";

type Props = {
	containers: Container[];
	pendingId?: string;
	onAction: (id: string, action: "start" | "stop", worker?: string) => void;
};

export function ContainerPanel({ containers, pendingId, onAction }: Props) {
	return (
		<Card>
			<CardHeader>
				<CardTitle>Containers</CardTitle>
				<CardAction>
					<Button
						variant="link"
						size="xs"
						nativeButton={false}
						render={<Link to="/dashboard/containers" />}
					>
						View all
					</Button>
				</CardAction>
			</CardHeader>
			<CardContent className="divide-y">
				{containers.length === 0 && (
					<p className="py-4 text-center text-muted-foreground">
						Nothing running yet. Start with “Deploy Service” above.
					</p>
				)}
				{containers.slice(0, 8).map((c) => (
					<div key={c.id} className="flex items-center gap-3 py-2">
						<span
							title={c.status}
							className={`size-2 shrink-0 rounded-full bg-current ${statusColor[c.status]}`}
						/>
						<div className="flex min-w-0 flex-1 items-baseline gap-2">
							<span className="truncate text-sm font-medium">{c.name}</span>
							{c.worker_name && <span className="text-muted-foreground">on {c.worker_name}</span>}
							<span className="hidden truncate font-mono text-muted-foreground sm:block">
								{c.image}
							</span>
						</div>
						<Hint text={c.status === "running" ? "Stop" : "Start"}>
							<Button
								variant="ghost"
								size="icon-sm"
								aria-label={`${c.status === "running" ? "Stop" : "Start"} ${c.name}`}
								disabled={pendingId === c.id}
								onClick={() =>
									onAction(c.id, c.status === "running" ? "stop" : "start", c.worker_id)
								}
							>
								{c.status === "running" ? <Square /> : <Play />}
							</Button>
						</Hint>
						<Hint text="Details and logs">
							<Button
								variant="ghost"
								size="icon-sm"
								aria-label={`Open ${c.name}`}
								nativeButton={false}
								render={<Link to={containerHref(c)} />}
							>
								<ChevronRight />
							</Button>
						</Hint>
					</div>
				))}
			</CardContent>
		</Card>
	);
}
