<script lang="ts">
import { TriangleAlert } from "@lucide/svelte";

let { missing, subject }: { missing?: string[] | null; subject: string } = $props();

const names: Record<string, string> = { cpu: "CPU", memory: "memory" };
const limits = $derived((missing ?? []).map((m) => names[m] ?? m).join(" and "));
</script>

{#if limits}
	<div
		class="flex items-start gap-2 text-xs text-amber-400 bg-amber-500/10 border border-amber-500/20 rounded-lg px-3 py-2"
	>
		<TriangleAlert class="size-3.5 shrink-0 mt-0.5" />
		<span>
			{subject} does not enforce {limits} limits, because cgroups are not delegated to it. See
			docs/operations.md.
		</span>
	</div>
{/if}
