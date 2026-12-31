<script lang="ts">
import { KeyRoundIcon, RocketIcon, Trash2Icon } from "@lucide/svelte";
import { createMutation, createQuery, useQueryClient } from "@tanstack/svelte-query";

import { servicesApi } from "#lib/api/v1/manifest/index.ts";
import { projectsApi, type Secret } from "#lib/api/v1/projects/index.ts";
import { Button } from "#lib/components/ui/button/index.js";
import { Input } from "#lib/components/ui/input/index.ts";
import { auth } from "#lib/features/auth/auth.svelte.ts";
import { projectKeys, projectQueries } from "#lib/features/projects/queries.ts";

let { projectId }: { projectId: string } = $props();

// Only administrators change secrets, members use them.
const isAdmin = $derived(auth.user?.role === "admin");
const qc = useQueryClient();
// Until then the list is polled for the services that were redeployed.
let redeploying = $state<string[]>([]);
const query = createQuery(() => ({
	...projectQueries.secrets(projectId),
	// Read here, not in a callback: only then does a redeploy start the polling.
	refetchInterval: redeploying.length > 0 ? 3000 : (false as const),
}));
const outdated = $derived(
	(query.data ?? []).flatMap((s) => (s.services ?? []).filter((u) => u.outdated).map((u) => u.id))
);
$effect(() => {
	if (redeploying.some((id) => !outdated.includes(id))) {
		redeploying = redeploying.filter((id) => outdated.includes(id));
	}
});

let name = $state("");
let value = $state("");
let error = $state<string | null>(null);

const refresh = () => qc.invalidateQueries({ queryKey: projectKeys.secrets(projectId) });
const onError = (e: unknown) => (error = e instanceof Error ? e.message : "The request failed");

const setMutation = createMutation(() => ({
	mutationFn: () => projectsApi.setSecret(projectId, name.trim(), value),
	onSuccess: () => {
		name = "";
		value = "";
		error = null;
		refresh();
	},
	onError,
}));

const deleteMutation = createMutation(() => ({
	mutationFn: (secret: string) => projectsApi.deleteSecret(projectId, secret),
	onSuccess: () => {
		error = null;
		refresh();
	},
	onError,
}));

const redeployMutation = createMutation(() => ({
	mutationFn: (serviceId: string) => servicesApi.redeploy(serviceId),
	onSuccess: (_, serviceId) => {
		redeploying = [...redeploying, serviceId];
		// A redeploy that fails stays outdated: stop asking at some point.
		setTimeout(() => (redeploying = redeploying.filter((id) => id !== serviceId)), 120_000);
	},
	onError,
}));

const exists = $derived((query.data ?? []).some((s: Secret) => s.name === name.trim()));
</script>

<div class="bg-card border rounded-xl overflow-hidden">
	<div class="px-4 py-3 border-b flex items-center gap-2 text-sm font-medium">
		<KeyRoundIcon class="size-3.5" />
		Secrets
	</div>

	<div class="divide-y">
		{#each query.data ?? [] as secret (secret.name)}
			<div class="px-4 py-3 space-y-2">
				<div class="flex items-center gap-3 text-xs">
					<span class="font-mono font-medium">{secret.name}</span>
					<span class="text-muted-foreground">version {secret.version}</span>
					<span class="text-muted-foreground truncate">
						{(secret.services ?? []).map((s) => s.name).join(", ")}
					</span>
					{#if isAdmin}
						<Button
							variant="ghost"
							size="sm"
							class="ml-auto"
							aria-label="Delete {secret.name}"
							disabled={(secret.services ?? []).length > 0 || deleteMutation.isPending}
							onclick={() => deleteMutation.mutate(secret.name)}
						>
							<Trash2Icon class="size-3.5" />
						</Button>
					{/if}
				</div>
				{#each (secret.services ?? []).filter((s) => s.outdated) as service (service.id)}
					<div
						class="flex items-center gap-2 text-xs text-amber-400 bg-amber-500/10 border border-amber-500/20 rounded-lg px-3 py-2"
					>
						<span>{service.name} still runs with the old value.</span>
						<Button
							variant="outline"
							size="sm"
							class="ml-auto"
							disabled={redeployMutation.isPending || redeploying.includes(service.id)}
							onclick={() => redeployMutation.mutate(service.id)}
						>
							<RocketIcon class="size-3.5 mr-1.5" />
							{redeploying.includes(service.id) ? "Redeploying…" : "Redeploy"}
						</Button>
					</div>
				{/each}
			</div>
		{:else}
			<p class="px-4 py-6 text-sm text-muted-foreground text-center">
				{query.isError ? "The secrets could not be loaded" : "No secrets yet"}
			</p>
		{/each}
	</div>

	{#if isAdmin}
		<form
			class="p-4 border-t flex flex-wrap gap-2"
			onsubmit={(e) => {
				e.preventDefault();
				setMutation.mutate();
			}}
		>
			<Input class="w-48 font-mono" placeholder="Name" aria-label="Secret name" bind:value={name} />
			<Input
				class="flex-1 min-w-48 font-mono"
				type="password"
				autocomplete="new-password"
				placeholder="Value"
				aria-label="Secret value"
				bind:value
			/>
			<Button type="submit" disabled={!name.trim() || !value || setMutation.isPending}>
				{exists ? "Replace value" : "Add secret"}
			</Button>
			{#if error}
				<p class="w-full text-xs text-destructive">{error}</p>
			{/if}
		</form>
	{/if}
</div>
