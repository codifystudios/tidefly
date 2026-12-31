<script lang="ts">
import { createMutation, createQuery, useQueryClient } from "@tanstack/svelte-query";

import { servicesApi } from "#lib/api/v1/manifest/index.ts";
import type { EnvVar } from "#lib/api/v1/types/containers.ts";
import { Button } from "#lib/components/ui/button/index.js";

import EnvEditor, { envComplete, envRows, envVars, type Row } from "./EnvEditor.svelte";

let { serviceId }: { serviceId: string } = $props();

const qc = useQueryClient();
// Never from the cache: saving an old form would undo a later change.
const serviceQuery = createQuery(() => ({
	queryKey: ["manifest", serviceId],
	queryFn: () => servicesApi.get(serviceId),
	staleTime: 0,
	refetchOnMount: "always" as const,
	// A change is stored once it is rolled out.
	refetchInterval: (query) => (query.state.data?.service.status === "deploying" ? 2000 : false),
}));
const deploying = $derived(serviceQuery.data?.service.status === "deploying");
const projectId = $derived(serviceQuery.data?.service.project_id ?? "");

let rows = $state<Row[] | null>(null);
let saved = $state(false);
let error = $state<string | null>(null);

// The form is filled once, so that a refetch does not undo what is being typed.
$effect(() => {
	const manifest = serviceQuery.data?.service.manifest_json;
	if (rows || !manifest || !serviceQuery.isFetchedAfterMount || deploying) return;
	const env: EnvVar[] = JSON.parse(manifest).spec?.container?.env ?? [];
	rows = envRows(env);
});

const complete = $derived(envComplete(rows ?? []));

const saveMutation = createMutation(() => ({
	mutationFn: () => servicesApi.update(serviceId, { env: envVars(rows ?? []) }),
	onSuccess: () => {
		saved = true;
		error = null;
		void qc.invalidateQueries({ queryKey: ["manifest", serviceId] });
	},
	onError: (e: unknown) => {
		saved = false;
		error = e instanceof Error ? e.message : "Failed to save";
	},
}));
</script>

<div class="bg-card border rounded-xl overflow-hidden">
	<div class="px-4 py-3 border-b">
		<h2 class="text-sm font-medium">Variables of the service</h2>
	</div>

	{#if !rows}
		<p class="px-4 py-6 text-sm text-muted-foreground text-center">
			{#if serviceQuery.isError}
				The service could not be loaded
			{:else if deploying}
				The service is being deployed, its variables show once that is done.
			{:else}
				Loading…
			{/if}
		</p>
	{:else}
		<form
			class="p-4 space-y-2"
			onsubmit={(e) => {
				e.preventDefault();
				saveMutation.mutate();
			}}
		>
			<EnvEditor bind:rows {projectId} />

			<div class="flex items-center gap-2 pt-2">
				<Button type="submit" size="sm" disabled={!complete || saveMutation.isPending}>
					Save and replace containers
				</Button>
				{#if projectId}
					<a class="text-xs text-primary hover:underline" href="/dashboard/projects/{projectId}">
						Manage secrets
					</a>
				{/if}
			</div>
			{#if saved}
				<p class="text-xs text-muted-foreground">
					Saved. The containers are being replaced, find them in the
					<a class="text-primary hover:underline" href="/dashboard/containers">container list</a>.
				</p>
			{/if}
			{#if error}
				<p class="text-xs text-destructive">{error}</p>
			{/if}
		</form>
	{/if}
</div>
