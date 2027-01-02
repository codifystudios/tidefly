import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card.tsx";
import type { Metrics } from "@/lib/live.ts";

function color(percent: number) {
	return percent > 80 ? "bg-destructive" : percent > 60 ? "bg-warning" : "bg-primary";
}

export function ResourcePanel({ metrics }: { metrics: Metrics | null }) {
	const values = [
		{ label: "CPU", percent: metrics?.cpu_percent },
		{ label: "Memory", percent: metrics?.mem_percent },
		{
			label: "Disk",
			percent: metrics?.disk_total ? (metrics.disk_used / metrics.disk_total) * 100 : undefined,
		},
	];
	return (
		<Card>
			<CardHeader>
				<CardTitle>Resources</CardTitle>
			</CardHeader>
			<CardContent className="space-y-4">
				{values.map(({ label, percent }) => (
					<div key={label}>
						<div className="mb-1.5 flex justify-between">
							<span className="text-muted-foreground">{label}</span>
							<span className="tabular-nums">
								{percent === undefined ? "—" : `${percent.toFixed(1)}%`}
							</span>
						</div>
						<div className="h-1.5 overflow-hidden rounded-sm bg-muted">
							<div
								className={`h-full transition-all ${color(percent ?? 0)}`}
								style={{ width: `${Math.min(percent ?? 0, 100)}%` }}
							/>
						</div>
					</div>
				))}
			</CardContent>
		</Card>
	);
}
