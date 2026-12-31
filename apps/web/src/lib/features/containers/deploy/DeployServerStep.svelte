<script lang="ts">
import { CheckIcon, ServerIcon } from "@lucide/svelte";

import type { WorkerNode } from "#lib/api/v1/agent/index.ts";

let { workers, workerId = $bindable() }: { workers: WorkerNode[]; workerId: string | null } =
	$props();
</script>

<div class="bg-card border rounded-xl p-6 space-y-3">
	<div>
		<h2 class="font-semibold">Deploy Target</h2>
		<p class="text-sm text-muted-foreground mt-0.5">
			Choose which server to deploy this service on.
		</p>
	</div>
	<button
		onclick={() => (workerId = null)}
		class="w-full flex items-center gap-3 px-4 py-3.5 rounded-xl border-2 text-left transition-all {workerId ===
		null
			? 'border-primary bg-primary/5'
			: 'border-border hover:border-primary/40 hover:bg-muted/50'}"
	>
		<span class="size-8 rounded-lg bg-muted flex items-center justify-center shrink-0">
			<ServerIcon class="size-4 text-muted-foreground" />
		</span>
		<span class="flex-1 min-w-0">
			<span class="text-sm font-medium block">
				Plane <span class="text-xs text-muted-foreground font-normal">(this server)</span>
			</span>
			<span class="text-xs text-muted-foreground">Default — runs locally on the Plane node</span>
		</span>
		{#if workerId === null}<CheckIcon class="size-4 text-primary shrink-0" />{/if}
	</button>
	{#each workers as w (w.id)}
		<button
			onclick={() => (workerId = w.id)}
			class="w-full flex items-center gap-3 px-4 py-3.5 rounded-xl border-2 text-left transition-all {workerId ===
			w.id
				? 'border-primary bg-primary/5'
				: 'border-border hover:border-primary/40 hover:bg-muted/50'}"
		>
			<span class="size-8 rounded-lg bg-muted flex items-center justify-center shrink-0">
				<ServerIcon class="size-4 text-muted-foreground" />
			</span>
			<span class="flex-1 min-w-0">
				<span class="text-sm font-medium block">{w.name}</span>
				<span class="text-xs text-muted-foreground font-mono">
					{w.last_seen_ip ?? ""}{w.os ? ` · ${w.os}/${w.arch}` : ""}
				</span>
			</span>
			{#if workerId === w.id}<CheckIcon class="size-4 text-primary shrink-0" />{/if}
		</button>
	{/each}
</div>
