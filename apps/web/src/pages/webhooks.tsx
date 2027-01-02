import { useQuery } from "@tanstack/react-query";
import { Plus } from "lucide-react";
import { useState } from "react";

import { NativeSelect } from "@/components/native-select.tsx";
import { Button } from "@/components/ui/button.tsx";
import { CreateDialog } from "@/features/webhooks/create-dialog.tsx";
import { WebhookCard } from "@/features/webhooks/webhook-card.tsx";
import { webhooksApi } from "@/lib/api/v1/webhooks/index.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export default function Webhooks() {
	const { projects } = useDashboard();
	const [chosen, setChosen] = useState("");
	const [creating, setCreating] = useState(false);
	const projectId = chosen || (projects[0]?.id ?? "");
	const query = useQuery({
		queryKey: ["webhooks", projectId],
		queryFn: () => webhooksApi.list(projectId),
		enabled: !!projectId,
		staleTime: 30_000,
	});
	const webhooks = query.data ?? [];

	return (
		<div className="space-y-4">
			<div className="flex items-center justify-between">
				<h1 className="text-lg font-semibold">Webhooks</h1>
				<Button disabled={!projectId} onClick={() => setCreating(true)}>
					<Plus /> Add webhook
				</Button>
			</div>
			{projects.length > 1 && (
				<label className="flex items-center gap-2">
					Project
					<NativeSelect
						className="w-56"
						value={projectId}
						onChange={(e) => setChosen(e.target.value)}
					>
						{projects.map((p) => (
							<option key={p.id} value={p.id}>
								{p.name}
							</option>
						))}
					</NativeSelect>
				</label>
			)}
			{query.error && <p className="text-destructive">{query.error.message}</p>}
			{(query.isSuccess || !projectId) && webhooks.length === 0 && (
				<p className="text-muted-foreground py-10 text-center">
					No webhooks yet. A webhook deploys when you push to your Git repository.
				</p>
			)}
			{webhooks.map((w) => (
				<WebhookCard key={w.id} projectId={projectId} webhook={w} />
			))}
			<CreateDialog projectId={projectId} open={creating} onOpenChange={setCreating} />
		</div>
	);
}
