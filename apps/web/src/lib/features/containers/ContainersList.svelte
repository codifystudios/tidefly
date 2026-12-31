<script lang="ts">
import { DatabaseIcon, FileCodeIcon, LayersIcon, SearchIcon } from "@lucide/svelte";
import { createMutation, useQueryClient } from "@tanstack/svelte-query";
import { getContext } from "svelte";

import { containersApi } from "#lib/api/v1/containers/index.js";
import { servicesApi } from "#lib/api/v1/manifest/index.ts";
import type { DashboardOverview } from "#lib/api/v1/types/dashboard.js";
import type { Container, ContainerStatus } from "#lib/api/v1/types/index.ts";
import { Button } from "#lib/components/ui/button/index.js";
import { auth } from "#lib/features/auth/auth.svelte.ts";
import { wsStore } from "#lib/stores/ws.svelte.ts";

import ContainerCards from "./list/ContainerCards.svelte";
import ContainerTable from "./list/ContainerTable.svelte";
import type { Action } from "./list/types.ts";

const ctx = getContext<{ data: DashboardOverview | undefined; isPending: boolean }>("dashboard");
const queryClient = useQueryClient();
const isAdmin = $derived(auth.user?.role === "admin");

function canDelete(c: Container): boolean {
	return isAdmin || !!c.labels?.["tidefly.project"] || !!c.labels?.["tidefly.service"];
}

const actionMutation = createMutation(() => ({
	mutationFn: async ({
		id,
		action,
		serviceId,
		worker,
	}: {
		id: string;
		action: Action;
		serviceId?: string;
		worker?: string;
	}): Promise<{ status: ContainerStatus }> => {
		if (action === "start") {
			const result = await containersApi.start(id, worker);
			await new Promise((r) => setTimeout(r, 1500));
			return result;
		}
		if (action === "stop") {
			const result = await containersApi.stop(id, worker);
			await new Promise((r) => setTimeout(r, 1500));
			return result;
		}
		if (action === "restart") {
			const result = await containersApi.restart(id, worker);
			await new Promise((r) => setTimeout(r, 2000));
			return result;
		}
		if (serviceId) await servicesApi.delete(serviceId);
		return { status: "exited" };
	},
	onSuccess: (_result, { id, action }) => {
		if (action === "delete") {
			wsStore.markDeleted(id);
		} else if (action === "stop") {
			wsStore.patchContainer(id, "exited");
		} else if (action === "start") {
			wsStore.patchContainer(id, "running");
		} else if (action === "restart") {
			wsStore.patchContainer(id, "restarting");
		}
	},
}));

type Filter = "all" | "running" | "stopped";
let filter = $state<Filter>("all");
let globalFilter = $state("");

function doAction(id: string, action: Action, serviceId?: string, worker?: string) {
	actionMutation.mutate({ id, action, serviceId, worker });
}

function pendingAction(id: string) {
	if (!actionMutation.isPending || actionMutation.variables?.id !== id) return null;
	return actionMutation.variables.action;
}

const allContainers = $derived(
	(wsStore.liveContainers ?? ctx.data?.containers ?? [])
		.filter((c) => !wsStore.deletedContainerIds.has(c.id))
		.map((c) =>
			wsStore.containerPatches[c.id]
				? { ...c, status: wsStore.containerPatches[c.id] as ContainerStatus }
				: c
		)
);
const isLoading = $derived(ctx.isPending);

const filteredData = $derived(
	allContainers.filter((c) => {
		const matchesFilter =
			filter === "all" ||
			(filter === "running" && c.status === "running") ||
			(filter === "stopped" && c.status !== "running");
		const matchesSearch =
			!globalFilter ||
			c.name.toLowerCase().includes(globalFilter.toLowerCase()) ||
			c.image.toLowerCase().includes(globalFilter.toLowerCase());
		return matchesFilter && matchesSearch;
	})
);

const runningCount = $derived(allContainers.filter((c) => c.status === "running").length);
</script>

<div class="space-y-4">
	{#if ctx.data?.unreachable_servers?.length}
		<p class="text-sm text-amber-500">
			Not reachable, their containers are missing: {ctx.data.unreachable_servers.join(", ")}
		</p>
	{/if}

	{#if isLoading}
		<div class="bg-card border rounded-xl overflow-hidden">
			{#each Array(4) as _, i (i)}
				<div class="px-4 py-3 border-b flex items-center gap-4 animate-pulse">
					<div class="size-2 rounded-full bg-muted shrink-0"></div>
					<div class="flex-1 space-y-1.5">
						<div class="h-3.5 bg-muted rounded w-40"></div>
						<div class="h-3 bg-muted rounded w-56"></div>
					</div>
				</div>
			{/each}
		</div>
	{:else if allContainers.length === 0}
		<div class="bg-card border rounded-xl p-8 text-center space-y-6">
			<div>
				<div class="size-12 rounded-xl bg-muted flex items-center justify-center mx-auto mb-3">
					<LayersIcon class="size-6 text-muted-foreground" />
				</div>
				<h2 class="font-semibold">No containers yet</h2>
				<p class="text-sm text-muted-foreground mt-1">
					Deploy a pre-configured service or bring your own Dockerfile / Compose file.
				</p>
			</div>
			<div class="grid gap-3 sm:grid-cols-2 max-w-md mx-auto">
				<a href="/dashboard/containers/templates" class="block">
					<div
						class="bg-muted/50 border rounded-xl p-4 text-left hover:border-primary/50 hover:bg-muted/80 transition-all h-full"
					>
						<div class="bg-blue-500/10 rounded-lg p-2 w-fit mb-3">
							<DatabaseIcon class="size-4 text-blue-500" />
						</div>
						<p class="text-sm font-medium">From Template</p>
						<p class="text-xs text-muted-foreground mt-0.5">
							One-click deploy for Postgres, Redis, and more
						</p>
					</div>
				</a>
				<a href="/dashboard/containers/new" class="block">
					<div
						class="bg-muted/50 border rounded-xl p-4 text-left hover:border-primary/50 hover:bg-muted/80 transition-all h-full"
					>
						<div class="bg-primary/10 rounded-lg p-2 w-fit mb-3">
							<FileCodeIcon class="size-4 text-primary" />
						</div>
						<p class="text-sm font-medium">Custom Deploy</p>
						<p class="text-xs text-muted-foreground mt-0.5">
							Bring your own Dockerfile or docker-compose.yml
						</p>
					</div>
				</a>
			</div>
		</div>
	{:else}
		<div class="flex items-center gap-3 flex-wrap">
			<div class="relative flex-1 min-w-48 max-w-xs">
				<SearchIcon
					class="absolute left-2.5 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground"
				/>
				<input
					type="text"
					placeholder="Search containers..."
					bind:value={globalFilter}
					class="w-full pl-8 pr-3 py-1.5 text-sm bg-muted/50 border rounded-lg focus:outline-none focus:ring-1 focus:ring-ring"
				/>
			</div>
			<div class="flex rounded-lg border overflow-hidden shrink-0">
				{#each ["all", "running", "stopped"] as f (f)}
					<button
						onclick={() => (filter = f as Filter)}
						class="px-3 py-1.5 text-xs font-medium transition-colors {filter === f
							? 'bg-primary text-primary-foreground'
							: 'hover:bg-muted text-muted-foreground'}"
					>
						{f.charAt(0).toUpperCase() + f.slice(1)}
						{#if f === "running"}
							<span class="ml-1 text-green-500">{runningCount}</span>
						{:else if f === "all"}
							<span class="ml-1 opacity-60">{allContainers.length}</span>
						{/if}
					</button>
				{/each}
			</div>
		</div>

		<div class="bg-card border rounded-xl overflow-hidden">
			{#if filteredData.length === 0}
				<div class="px-4 py-10 text-center space-y-3">
					<p class="text-sm text-muted-foreground">No containers match your filter</p>
					<div class="flex items-center justify-center gap-2 flex-wrap">
						<Button
							size="sm"
							variant="ghost"
							onclick={() => {
								globalFilter = "";
								filter = "all";
							}}
						>
							Clear filter
						</Button>
						<span class="text-muted-foreground text-xs">or</span>
						<a href="/dashboard/containers/new">
							<Button size="sm" variant="outline">
								<FileCodeIcon class="size-3.5 mr-1.5" /> Deploy new container
							</Button>
						</a>
					</div>
				</div>
			{:else}
				<ContainerTable containers={filteredData} {pendingAction} {canDelete} {doAction} />
				<ContainerCards containers={filteredData} {pendingAction} {canDelete} {doAction} />
			{/if}
		</div>
	{/if}
</div>
