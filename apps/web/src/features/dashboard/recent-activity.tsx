import { Badge } from "@/components/ui/badge.tsx";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card.tsx";
import type { Notification } from "@/lib/api/v1/types/index.ts";

function color(severity: string) {
	if (severity === "FATAL" || severity === "ERROR") return "bg-destructive";
	return severity === "WARN" ? "bg-warning" : "bg-muted-foreground";
}

function ago(date: string) {
	const minutes = Math.floor((Date.now() - new Date(date).getTime()) / 60_000);
	if (minutes < 1) return "just now";
	if (minutes < 60) return `${minutes}m ago`;
	const hours = Math.floor(minutes / 60);
	return hours < 24 ? `${hours}h ago` : `${Math.floor(hours / 24)}d ago`;
}

export function RecentActivity({ notifications }: { notifications: Notification[] }) {
	if (!notifications.length) return null;
	return (
		<Card>
			<CardHeader>
				<CardTitle>Recent Activity</CardTitle>
			</CardHeader>
			<CardContent className="divide-y">
				{notifications.map((n) => (
					<div key={n.id} className="flex items-start gap-3 py-2">
						<span className={`mt-1.5 size-1.5 shrink-0 rounded-full ${color(n.severity)}`} />
						<div className="min-w-0 flex-1">
							<div className="flex gap-2">
								<span className="truncate font-medium">{n.container_name || "system"}</span>
								<span className="text-muted-foreground shrink-0">{ago(n.updated_at)}</span>
							</div>
							<p className="text-muted-foreground truncate">{n.message}</p>
						</div>
						{n.occurrence_count > 1 && <Badge variant="secondary">×{n.occurrence_count}</Badge>}
					</div>
				))}
			</CardContent>
		</Card>
	);
}
