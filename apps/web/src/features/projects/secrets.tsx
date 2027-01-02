import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Rocket, Trash2 } from "lucide-react";
import { useState } from "react";

import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Warning } from "@/components/warning.tsx";
import { servicesApi } from "@/lib/api/v1/manifest/index.ts";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export function Secrets({ projectId }: { projectId: string }) {
	// Only administrators change secrets, members use them.
	const { isAdmin } = useDashboard();
	const queries = useQueryClient();
	// Until then the list is polled for the services that were redeployed.
	const [redeploying, setRedeploying] = useState<string[]>([]);
	const [name, setName] = useState("");
	const [value, setValue] = useState("");

	const query = useQuery({
		queryKey: ["secrets", projectId],
		queryFn: () => projectsApi.listSecrets(projectId),
		staleTime: 0,
		refetchInterval: (q) =>
			(q.state.data ?? []).some((s) =>
				(s.services ?? []).some((u) => u.outdated && redeploying.includes(u.id))
			)
				? 3000
				: false,
	});
	const secrets = query.data ?? [];
	const refresh = () => queries.invalidateQueries({ queryKey: ["secrets", projectId] });

	const set = useMutation({
		mutationFn: () => projectsApi.setSecret(projectId, name.trim(), value),
		onSuccess: () => {
			setName("");
			setValue("");
			return refresh();
		},
	});
	const remove = useMutation({
		mutationFn: (secret: string) => projectsApi.deleteSecret(projectId, secret),
		onSuccess: refresh,
	});
	const redeploy = useMutation({
		mutationFn: (serviceId: string) => servicesApi.redeploy(serviceId),
		onSuccess: (_, serviceId) => {
			setRedeploying((old) => [...old, serviceId]);
			// A redeploy that fails stays outdated: stop asking at some point.
			setTimeout(() => setRedeploying((old) => old.filter((id) => id !== serviceId)), 120_000);
			return refresh();
		},
	});

	const failed = set.error ?? remove.error ?? redeploy.error;
	const exists = secrets.some((s) => s.name === name.trim());

	return (
		<Panel title="Secrets">
			{secrets.length === 0 && (
				<p className="text-muted-foreground">
					{query.isError ? "The secrets could not be loaded" : "No secrets yet"}
				</p>
			)}
			{secrets.map((secret) => (
				<div key={secret.name} className="space-y-2">
					<div className="flex items-center gap-3">
						<span className="font-mono font-medium">{secret.name}</span>
						<span className="text-muted-foreground">version {secret.version}</span>
						<span className="truncate text-muted-foreground">
							{(secret.services ?? []).map((s) => s.name).join(", ")}
						</span>
						{isAdmin && (
							<Button
								variant="ghost"
								size="icon-sm"
								className="ml-auto"
								aria-label={`Delete ${secret.name}`}
								disabled={(secret.services ?? []).length > 0 || remove.isPending}
								onClick={() => remove.mutate(secret.name)}
							>
								<Trash2 />
							</Button>
						)}
					</div>
					{(secret.services ?? [])
						.filter((s) => s.outdated)
						.map((service) => (
							<Warning key={service.id}>
								{service.name} still runs with the old value.{" "}
								<Button
									variant="outline"
									size="xs"
									disabled={redeploy.isPending || redeploying.includes(service.id)}
									onClick={() => redeploy.mutate(service.id)}
								>
									<Rocket />
									{redeploying.includes(service.id) ? "Redeploying…" : "Redeploy"}
								</Button>
							</Warning>
						))}
				</div>
			))}
			{isAdmin && (
				<form
					className="flex flex-wrap gap-2 border-t pt-3"
					onSubmit={(e) => {
						e.preventDefault();
						set.mutate();
					}}
				>
					<Input
						className="w-48 font-mono"
						placeholder="Name"
						aria-label="Secret name"
						value={name}
						onChange={(e) => setName(e.target.value)}
					/>
					<Input
						className="min-w-48 flex-1 font-mono"
						type="password"
						autoComplete="new-password"
						placeholder="Value"
						aria-label="Secret value"
						value={value}
						onChange={(e) => setValue(e.target.value)}
					/>
					<Button type="submit" disabled={!name.trim() || !value || set.isPending}>
						{exists ? "Replace value" : "Add secret"}
					</Button>
				</form>
			)}
			{failed && <p className="text-destructive">{failed.message}</p>}
		</Panel>
	);
}
