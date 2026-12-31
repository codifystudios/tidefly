<script lang="ts" module>
export type Row = { id: number; name: string; secret: boolean; text: string };

let nextId = 0;

export function envRows(env: EnvVar[]): Row[] {
	return env.map((e) => ({
		id: nextId++,
		name: e.name,
		secret: !!e.secret,
		text: e.secret ?? e.value ?? "",
	}));
}

export function envVars(rows: Row[]): EnvVar[] {
	return rows.map((r) =>
		r.secret ? { name: r.name.trim(), secret: r.text } : { name: r.name.trim(), value: r.text }
	);
}

export function envComplete(rows: Row[]): boolean {
	return rows.every((r) => r.name.trim() !== "" && (!r.secret || !!r.text));
}
</script>

<script lang="ts">
import { PlusIcon, Trash2Icon } from "@lucide/svelte";
import { createQuery } from "@tanstack/svelte-query";

import type { EnvVar } from "#lib/api/v1/types/containers.ts";
import { Button } from "#lib/components/ui/button/index.js";
import { Input } from "#lib/components/ui/input/index.ts";
import { projectQueries } from "#lib/features/projects/queries.ts";

// Without a project there are no secrets to choose from.
let { rows = $bindable(), projectId }: { rows: Row[]; projectId: string } = $props();

const secretsQuery = createQuery(() => ({
	...projectQueries.secrets(projectId),
	enabled: projectId !== "",
}));
</script>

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
			<Input class="flex-1 font-mono" aria-label="Value of {row.name}" bind:value={row.text} />
		{/if}
		<Button variant="ghost" aria-label="Remove {row.name}" onclick={() => rows.splice(i, 1)}>
			<Trash2Icon class="size-3.5" />
		</Button>
	</div>
{/each}

<Button
	variant="outline"
	size="sm"
	onclick={() => rows.push({ id: nextId++, name: "", secret: false, text: "" })}
>
	<PlusIcon class="size-3.5 mr-1.5" /> Add variable
</Button>
