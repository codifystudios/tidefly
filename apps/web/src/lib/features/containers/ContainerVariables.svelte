<script lang="ts">
import { PlusIcon, Trash2Icon } from "@lucide/svelte";
import { createMutation, createQuery, useQueryClient } from "@tanstack/svelte-query";

import { servicesApi } from "#lib/api/v1/manifest/index.ts";
import type { EnvVar } from "#lib/api/v1/types/containers.ts";
import { Button } from "#lib/components/ui/button/index.js";
import { Input } from "#lib/components/ui/input/index.ts";
import { projectQueries } from "#lib/features/projects/queries.ts";

let { serviceId }: { serviceId: string } = $props();

type Row = { id: number; name: string; secret: boolean; text: string };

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
const secretsQuery = createQuery(() => projectQueries.secrets(projectId));

let rows = $state<Row[] | null>(null);
let nextId = 0;
let saved = $state(false);
let error = $state<string | null>(null);

// The form is filled once, so that a refetch does not undo what is being typed.
$effect(() => {
	const manifest = serviceQuery.data?.service.manifest_json;
	if (rows || !manifest || !serviceQuery.isFetchedAfterMount || deploying) return;
	const env: EnvVar[] = JSON.parse(manifest).spec?.container?.env ?? [];
	rows = env.map((e) => ({
		id: nextId++,
		name: e.name,
		secret: !!e.secret,
		text: e.secret ?? e.value ?? "",
	}));
});

const complete = $derived(
	(rows ?? []).every((r) => r.name.trim() !== "" && (!r.secret || r.text !== ""))
);

const saveMutation = createMutation(() => ({
	mutationFn: () =>
		servicesApi.update(serviceId, {
			env: (rows ?? []).map((r) =>
				r.secret ? { name: r.name.trim(), secret: r.text } : { name: r.name.trim(), value: r.text }
			),
		}),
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
			{#each rows as row, i (row.id)}
				<div class="flex gap-2">
					<Input class="w-56 font-mono" aria-label="Variable name" bind:value={row.name} />
					<select
						class="border-input bg-background rounded-md border px-2 text-sm"
						aria-label="Kind of {row.name}"
						value={row.secret ? "secret" : "value"}
						onchange={(e) => {
							row.secret = e.currentTarget.value === "secret";
							row.text = "";
						}}
					>
						<option value="value">Value</option>
						<option value="secret" disabled={!projectId}>Secret</option>
					</select>
					{#if row.secret}
						<select
							class="border-input bg-background flex-1 rounded-md border px-2 text-sm font-mono"
							aria-label="Secret for {row.name}"
							bind:value={row.text}
						>
							<option value="" disabled>Choose a secret</option>
							{#each secretsQuery.data ?? [] as secret (secret.name)}
								<option value={secret.name}>{secret.name}</option>
							{/each}
						</select>
					{:else}
						<Input
							class="flex-1 font-mono"
							aria-label="Value of {row.name}"
							bind:value={row.text}
						/>
					{/if}
					<Button variant="ghost" aria-label="Remove {row.name}" onclick={() => rows?.splice(i, 1)}>
						<Trash2Icon class="size-3.5" />
					</Button>
				</div>
			{/each}

			<div class="flex items-center gap-2 pt-2">
				<Button
					variant="outline"
					size="sm"
					onclick={() => rows?.push({ id: nextId++, name: "", secret: false, text: "" })}
				>
					<PlusIcon class="size-3.5 mr-1.5" /> Add variable
				</Button>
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
