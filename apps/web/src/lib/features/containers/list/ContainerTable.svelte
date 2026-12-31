<script lang="ts">
import {
	ActivityIcon,
	CalendarIcon,
	ChevronRightIcon,
	CircleIcon,
	FileImageIcon,
	FolderPenIcon,
	HardDriveIcon,
	LoaderCircle,
	NetworkIcon,
	PlayIcon,
	RotateCcwIcon,
	SquareIcon,
} from "@lucide/svelte";

import { containerHref } from "#lib/api/v1/containers/index.ts";
import type { Container } from "#lib/api/v1/types/index.ts";
import { Badge } from "#lib/components/ui/badge/index.ts";
import { Button } from "#lib/components/ui/button/index.ts";

import DeleteContainer from "./DeleteContainer.svelte";
import { hiddenNetwork, statusColor, statusDot } from "./status.ts";
import type { Action } from "./types.ts";

let {
	containers,
	pendingAction,
	canDelete,
	doAction,
}: {
	containers: Container[];
	pendingAction: (id: string) => Action | null;
	canDelete: (c: Container) => boolean;
	doAction: (id: string, action: Action, serviceId?: string, worker?: string) => void;
} = $props();

const isPending = (id: string) => pendingAction(id) !== null;

function formatDate(iso: string) {
	return new Date(iso).toLocaleDateString("de-DE", {
		day: "2-digit",
		month: "2-digit",
		year: "numeric",
	});
}
</script>

<div class="hidden md:block">
	<div
		class="grid grid-cols-[2rem_minmax(0,14rem)_10rem_minmax(0,1fr)_minmax(0,1fr)_7rem_9rem] px-4 py-2.5 border-b gap-6 items-center"
	>
		<div></div>
		<div class="text-xs font-medium text-muted-foreground flex items-center gap-1">
			<FolderPenIcon class="size-3" /> Name
		</div>
		<div class="text-xs font-medium text-muted-foreground flex items-center gap-1">
			<FileImageIcon class="size-3" /> Image
		</div>
		<div class="text-xs font-medium text-muted-foreground flex items-center gap-1">
			<HardDriveIcon class="size-3" /> Volumes
		</div>
		<div class="text-xs font-medium text-muted-foreground flex items-center gap-1">
			<NetworkIcon class="size-3" /> Networks
		</div>
		<div class="text-xs font-medium text-muted-foreground flex items-center gap-1">
			<CalendarIcon class="size-3" /> Created
		</div>
		<div class="text-xs font-medium text-muted-foreground flex items-center gap-1">
			<ActivityIcon class="size-3" /> Actions
		</div>
	</div>

	{#each containers as c (c.id)}
		<div
			class="grid grid-cols-[2rem_minmax(0,14rem)_10rem_minmax(0,1fr)_minmax(0,1fr)_7rem_9rem] px-4 py-3 border-b last:border-0 hover:bg-muted/30 transition-colors gap-6 items-center"
		>
			<div class="flex items-center justify-center">
				{#if isPending(c.id)}
					<LoaderCircle class="size-3 animate-spin text-muted-foreground" />
				{:else}
					<CircleIcon class="size-2 fill-current" style="color: {statusDot[c.status]}" />
				{/if}
			</div>

			<div class="min-w-0">
				<a href={containerHref(c)} class="text-sm font-medium hover:underline block truncate">
					{c.name}
				</a>
				{#if c.worker_name}
					<span class="text-xs text-muted-foreground">on {c.worker_name}</span>
				{/if}
				{#if isPending(c.id)}
					<span class="text-xs text-muted-foreground">
						{#if pendingAction(c.id) === "stop"}
							Stopping…
						{:else if pendingAction(c.id) === "restart"}
							Restarting…
						{:else if pendingAction(c.id) === "start"}
							Starting…
						{:else}
							Working…
						{/if}
					</span>
				{:else if (c.ports ?? []).length > 0}
					<div class="flex gap-1 mt-0.5 flex-wrap">
						{#each (c.ports ?? []).slice(0, 2) as p}
							{#if p.host_port}
								<span class="text-xs text-muted-foreground">{p.host_port}:{p.container_port}</span>
							{/if}
						{/each}
					</div>
				{:else}
					<span class="text-xs capitalize {statusColor[c.status]}">{c.status}</span>
				{/if}
			</div>

			<div>
				<Badge
					variant="outline"
					class="text-xs font-normal rounded-sm border-green-500/30 text-green-500 bg-green-500/10 max-w-full truncate"
				>
					{c.image}
				</Badge>
			</div>

			<div class="flex flex-wrap gap-1 min-w-0">
				{#if c.mounts && c.mounts.length > 0}
					{#each c.mounts.slice(0, 2) as m}
						<a
							href="/dashboard/volumes?q={encodeURIComponent(m.source)}"
							onclick={(e) => e.stopPropagation()}
							class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-xs bg-amber-500/10 text-amber-500 hover:bg-amber-500/20 transition-colors border border-amber-500/20 max-w-full truncate"
						>
							<HardDriveIcon class="size-2.5 shrink-0" />
							<span class="truncate">{m.source}</span>
						</a>
					{/each}
				{:else}
					<span class="text-xs text-muted-foreground/40">—</span>
				{/if}
			</div>

			<div class="flex flex-wrap gap-1 min-w-0">
				{#if c.networks && c.networks.length > 0}
					{#each c.networks.filter((n: string) => !hiddenNetwork(n)).slice(0, 2) as n}
						<a
							href="/dashboard/networks?q={encodeURIComponent(n)}"
							onclick={(e) => e.stopPropagation()}
							class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-xs bg-blue-500/10 text-blue-400 hover:bg-blue-500/20 transition-colors border border-blue-500/20 max-w-full truncate"
						>
							<NetworkIcon class="size-2.5 shrink-0" />
							<span class="truncate">{n}</span>
						</a>
					{/each}
				{:else}
					<span class="text-xs text-muted-foreground/40">—</span>
				{/if}
			</div>

			<div>
				<span class="text-xs text-muted-foreground whitespace-nowrap">
					{formatDate(c.created)}
				</span>
			</div>

			<div class="flex items-center gap-0.5">
				{#if c.status === "running"}
					<Button
						variant="ghost"
						size="icon"
						class="size-7 cursor-pointer"
						disabled={isPending(c.id)}
						onclick={() => doAction(c.id, "stop", undefined, c.worker_id)}
					>
						{#if pendingAction(c.id) === "stop"}
							<LoaderCircle class="size-3 animate-spin" />
						{:else}
							<SquareIcon class="size-3" />
						{/if}
					</Button>
					<Button
						variant="ghost"
						size="icon"
						class="size-7 cursor-pointer"
						disabled={isPending(c.id)}
						onclick={() => doAction(c.id, "restart", undefined, c.worker_id)}
					>
						{#if pendingAction(c.id) === "restart"}
							<LoaderCircle class="size-3 animate-spin" />
						{:else}
							<RotateCcwIcon class="size-3" />
						{/if}
					</Button>
				{:else}
					<Button
						variant="ghost"
						size="icon"
						class="size-7 cursor-pointer"
						disabled={isPending(c.id)}
						onclick={() => doAction(c.id, "start", undefined, c.worker_id)}
					>
						{#if pendingAction(c.id) === "start"}
							<LoaderCircle class="size-3 animate-spin" />
						{:else}
							<PlayIcon class="size-3" />
						{/if}
					</Button>
					<span class="inline-block w-7"></span>
				{/if}

				{#if canDelete(c)}
					<DeleteContainer
						name={c.name}
						disabled={isPending(c.id)}
						ondelete={() => doAction(c.id, "delete", c.labels?.["tidefly.service-id"], c.worker_id)}
					/>
				{/if}

				<a href={containerHref(c)} class="inline-flex items-center justify-center size-7">
					<ChevronRightIcon class="size-4 text-muted-foreground" />
				</a>
			</div>
		</div>
	{/each}
</div>
