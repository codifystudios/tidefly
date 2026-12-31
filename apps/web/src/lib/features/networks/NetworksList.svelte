<script lang="ts">
import { goto } from "$app/navigation";
import { NetworkIcon, SearchIcon, Trash2Icon } from "@lucide/svelte";
import { createMutation, createQuery, useQueryClient } from "@tanstack/svelte-query";

import { networksApi } from "#lib/api/v1/networks/index.ts";
import type { Network } from "#lib/api/v1/types/networks.js";
import * as AlertDialog from "#lib/components/ui/alert-dialog/index.js";
import { Button } from "#lib/components/ui/button/index.js";
import * as Table from "#lib/components/ui/table/index.js";
import * as Tooltip from "#lib/components/ui/tooltip/index.js";
import { auth } from "#lib/features/auth/auth.svelte.ts";

const isAdmin = $derived(auth.user?.role === "admin");
const queryClient = useQueryClient();
const query = createQuery(() => ({
	queryKey: ["networks"],
	queryFn: () => networksApi.list(),
}));
const deleteMutation = createMutation(() => ({
	mutationFn: (id: string) => networksApi.delete(id),
	onSuccess: () => queryClient.invalidateQueries({ queryKey: ["networks"] }),
}));

let filter = $state("");
let usedBy = $state<Record<string, { id: string; name: string }[]>>({});
let deleteTarget = $state<Network | null>(null);

const networks = $derived(
	(query.data ?? []).filter((n) => n.name.toLowerCase().includes(filter.toLowerCase()))
);

// Not reactive: an answer must not start the lookups again.
const asked = new Set<string>();

$effect(() => {
	for (const n of query.data ?? []) {
		if (!asked.has(n.id)) fetchContainers(n.id);
		asked.add(n.id);
	}
});

async function fetchContainers(id: string) {
	try {
		usedBy[id] = (await networksApi.containers(id)) ?? [];
	} catch {
		// Unknown usage keeps the delete button locked.
	}
}
</script>

<div class="space-y-4">
	<div>
		<h1 class="text-lg font-semibold">Networks</h1>
		<p class="text-sm text-muted-foreground">{query.data?.length ?? 0} total</p>
	</div>

	<div class="relative max-w-xs">
		<SearchIcon class="absolute left-2.5 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground" />
		<input
			type="text"
			placeholder="Search networks..."
			bind:value={filter}
			class="w-full pl-8 pr-3 py-1.5 text-sm bg-muted/50 border rounded-lg focus:outline-none focus:ring-1 focus:ring-ring"
		/>
	</div>

	{#if query.isError || deleteMutation.isError}
		<p class="text-sm text-destructive">{(query.error ?? deleteMutation.error)?.message}</p>
	{/if}

	<div class="bg-card border rounded-xl overflow-hidden">
		{#if query.isPending}
			{#each Array(3) as _, i (i)}
				<div class="px-4 py-3 border-b animate-pulse">
					<div class="h-3.5 bg-muted rounded w-48"></div>
				</div>
			{/each}
		{:else}
			<Table.Root>
				<Table.Header>
					<Table.Row class="border-b hover:bg-transparent">
						{#each ["Name", "Used by", "Driver", "Subnet", "Actions"] as label (label)}
							<Table.Head class="text-xs font-medium text-muted-foreground h-9 px-4">
								{label}
							</Table.Head>
						{/each}
					</Table.Row>
				</Table.Header>
				<Table.Body>
					{#each networks as network (network.id)}
						{@const containers = usedBy[network.id] ?? []}
						<Table.Row class="border-b last:border-0 hover:bg-muted/30">
							<Table.Cell class="px-4 py-3 font-mono text-sm font-medium">
								{network.name}
							</Table.Cell>
							<Table.Cell class="px-4 py-3">
								<div class="flex flex-wrap gap-1">
									{#each containers as ct (ct.id)}
										<button
											onclick={() => goto(`/dashboard/containers/${ct.id}`)}
											class="inline-flex items-center px-1.5 py-0.5 rounded text-xs font-medium bg-emerald-500/10 text-emerald-500 hover:bg-emerald-500/20 transition-colors"
										>
											{ct.name}
										</button>
									{:else}
										<span class="text-xs text-muted-foreground/50">—</span>
									{/each}
								</div>
							</Table.Cell>
							<Table.Cell class="px-4 py-3 text-xs text-muted-foreground">
								{network.driver}
							</Table.Cell>
							<Table.Cell class="px-4 py-3 text-xs text-muted-foreground font-mono">
								{network.ipam?.map((s) => s.subnet).join(", ") || "—"}
							</Table.Cell>
							<Table.Cell class="px-4 py-3">
								{#if isAdmin}
									{#if !usedBy[network.id]}
										<Trash2Icon class="size-3 m-2 text-muted-foreground opacity-30" />
									{:else if containers.length > 0}
										<Tooltip.Root>
											<Tooltip.Trigger>
												<Button
													variant="ghost"
													size="icon"
													class="size-7 text-muted-foreground cursor-not-allowed"
													disabled
												>
													<Trash2Icon class="size-3" />
												</Button>
											</Tooltip.Trigger>
											<Tooltip.Content>
												In use by: {containers.map((c) => c.name).join(", ")}
											</Tooltip.Content>
										</Tooltip.Root>
									{:else}
										<Button
											variant="ghost"
											size="icon"
											class="size-7 text-destructive hover:text-destructive"
											onclick={() => (deleteTarget = network)}
										>
											<Trash2Icon class="size-3" />
										</Button>
									{/if}
								{/if}
							</Table.Cell>
						</Table.Row>
					{:else}
						<Table.Row>
							<Table.Cell colspan={5} class="py-12 text-center">
								<NetworkIcon class="size-8 mx-auto mb-2 text-muted-foreground opacity-30" />
								<p class="text-sm text-muted-foreground">No networks found</p>
							</Table.Cell>
						</Table.Row>
					{/each}
				</Table.Body>
			</Table.Root>
		{/if}
	</div>
</div>

<AlertDialog.Root
	open={deleteTarget !== null}
	onOpenChange={(o) => {
		if (!o) deleteTarget = null;
	}}
>
	<AlertDialog.Content>
		<AlertDialog.Header>
			<AlertDialog.Title>Delete network "{deleteTarget?.name}"?</AlertDialog.Title>
			<AlertDialog.Description>This action cannot be undone.</AlertDialog.Description>
		</AlertDialog.Header>
		<AlertDialog.Footer>
			<AlertDialog.Cancel>Cancel</AlertDialog.Cancel>
			<AlertDialog.Action
				class="bg-destructive text-destructive-foreground hover:bg-destructive/90"
				onclick={() => {
					if (deleteTarget) deleteMutation.mutate(deleteTarget.id);
					deleteTarget = null;
				}}
			>
				Delete Network
			</AlertDialog.Action>
		</AlertDialog.Footer>
	</AlertDialog.Content>
</AlertDialog.Root>
