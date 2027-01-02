import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronDown, KeyRound, Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Confirm } from "@/components/confirm.tsx";
import { CopyField } from "@/components/copy-field.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card, CardContent } from "@/components/ui/card.tsx";
import type { Webhook } from "@/lib/api/v1/types/webhooks.ts";
import { webhooksApi } from "@/lib/api/v1/webhooks/index.ts";
import { formatDateTime } from "@/lib/format.ts";

const statusColor = (status?: string) =>
	status === "success"
		? "text-success"
		: status === "failed"
			? "text-destructive"
			: "text-muted-foreground";

const date = (iso?: string) => (iso ? formatDateTime(iso) : "—");

export function WebhookCard({ projectId, webhook }: { projectId: string; webhook: Webhook }) {
	const queries = useQueryClient();
	const [history, setHistory] = useState(false);
	const deliveries = useQuery({
		queryKey: ["webhooks", projectId, webhook.id, "deliveries"],
		queryFn: () => webhooksApi.deliveries(projectId, webhook.id),
		enabled: history,
		staleTime: 10_000,
	});
	const refresh = () => queries.invalidateQueries({ queryKey: ["webhooks", projectId] });
	const onError = (error: Error) => toast.error(error.message);
	const remove = useMutation({
		mutationFn: () => webhooksApi.delete(projectId, webhook.id),
		onSuccess: refresh,
		onError,
	});
	const rotate = useMutation({
		mutationFn: () => webhooksApi.rotate(projectId, webhook.id),
		onSuccess: refresh,
		onError,
	});

	return (
		<Card>
			<CardContent className="space-y-3">
				<div className="flex flex-wrap items-center gap-2">
					<span className="font-medium">{webhook.name}</span>
					{!webhook.active && <Badge variant="secondary">Disabled</Badge>}
					<Badge variant="outline">{webhook.provider}</Badge>
					<Badge variant="outline">{webhook.trigger_type}</Badge>
					{webhook.branch && <Badge variant="outline">{webhook.branch}</Badge>}
					<div className="ml-auto flex gap-1">
						<Confirm
							trigger={
								<Button
									variant="ghost"
									size="icon"
									aria-label={`Rotate secret of ${webhook.name}`}
									disabled={rotate.isPending}
								>
									<KeyRound />
								</Button>
							}
							title="Rotate webhook secret?"
							description="You must update your Git provider immediately."
							action="Rotate"
							onConfirm={() => rotate.mutate()}
						/>
						<Confirm
							trigger={
								<Button
									variant="ghost"
									size="icon"
									className="text-destructive"
									aria-label={`Delete ${webhook.name}`}
									disabled={remove.isPending}
								>
									<Trash2 />
								</Button>
							}
							title={`Delete webhook "${webhook.name}"?`}
							description="Pushes will no longer trigger a deploy through it."
							onConfirm={() => remove.mutate()}
						/>
					</div>
				</div>
				<CopyField label="Payload URL" value={webhook.url} />
				{rotate.data && (
					<>
						<p className="text-warning">New secret — copy it now, it won't be shown again.</p>
						<CopyField label="Secret" value={rotate.data.secret} />
					</>
				)}
				<p className="flex gap-4 text-muted-foreground">
					<span className={statusColor(webhook.last_status)}>
						{webhook.last_status || "never triggered"}
					</span>
					<span>{date(webhook.last_triggered_at)}</span>
					<span>{webhook.trigger_count} triggers</span>
				</p>
				<Button variant="ghost" aria-expanded={history} onClick={() => setHistory(!history)}>
					Delivery history <ChevronDown className={history ? "rotate-180" : ""} />
				</Button>
				{history && (
					<div className="space-y-1">
						{deliveries.isPending && <p className="text-muted-foreground">Loading…</p>}
						{deliveries.error && <p className="text-destructive">{deliveries.error.message}</p>}
						{deliveries.data?.length === 0 && (
							<p className="text-muted-foreground">No deliveries yet.</p>
						)}
						{(deliveries.data ?? []).map((d) => (
							<div key={d.id} className="border-b py-1 last:border-0">
								<div className="flex gap-2">
									<span className={statusColor(d.status)}>{d.status}</span>
									<span className="font-mono">{d.commit.slice(0, 7)}</span>
									<span className="truncate text-muted-foreground">
										{d.branch} {d.commit_msg}
									</span>
									<span className="ml-auto shrink-0 text-muted-foreground">
										{d.duration_ms}ms · {date(d.created_at)}
									</span>
								</div>
								{d.error_msg && <p className="text-destructive">{d.error_msg}</p>}
							</div>
						))}
					</div>
				)}
			</CardContent>
		</Card>
	);
}
