<script lang="ts">
import {
	ChevronRightIcon,
	CircleIcon,
	HardDriveIcon,
	LoaderCircle,
	NetworkIcon,
	PlayIcon,
	SquareIcon,
} from "@lucide/svelte";

import { containerHref } from "#lib/api/v1/containers/index.ts";
import type { Container } from "#lib/api/v1/types/index.ts";
import { Button } from "#lib/components/ui/button/index.ts";

import DeleteContainer from "./DeleteContainer.svelte";
import { hiddenNetwork, statusDot } from "./status.ts";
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
</script>

<div class="md:hidden divide-y">
	{#each containers as c (c.id)}
		<div class="px-4 py-3 flex items-start gap-3">
			{#if isPending(c.id)}
				<LoaderCircle class="size-3 animate-spin text-muted-foreground shrink-0 mt-1.5" />
			{:else}
				<CircleIcon
					class="size-2 fill-current shrink-0 mt-1.5"
					style="color: {statusDot[c.status]}"
				/>
			{/if}
			<div class="flex-1 min-w-0 space-y-1">
				<a href={containerHref(c)} class="text-sm font-medium hover:underline block truncate">
					{c.name}
				</a>
				{#if c.worker_name}
					<span class="text-xs text-muted-foreground">on {c.worker_name}</span>
				{/if}
				<div class="flex items-center gap-1.5 flex-wrap">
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
					{:else}
						<span class="text-xs text-muted-foreground truncate max-w-32">{c.image}</span>
						{#if c.mounts && c.mounts.length > 0}
							<a
								href="/dashboard/volumes?q={encodeURIComponent(c.mounts[0].source)}"
								class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-xs bg-amber-500/10 text-amber-500 border border-amber-500/20"
							>
								<HardDriveIcon class="size-2.5" />{c.mounts[0].source}
							</a>
						{/if}
						{#if c.networks && c.networks.filter((n: string) => !hiddenNetwork(n)).length > 0}
							{@const net = c.networks.filter((n: string) => !hiddenNetwork(n))[0]}
							<a
								href="/dashboard/networks?q={encodeURIComponent(net)}"
								class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded text-xs bg-blue-500/10 text-blue-400 border border-blue-500/20"
							>
								<NetworkIcon class="size-2.5" />{net}
							</a>
						{/if}
					{/if}
				</div>
			</div>
			<div class="flex items-center gap-0.5 shrink-0">
				{#if c.status === "running"}
					<Button
						variant="ghost"
						size="icon"
						class="size-7"
						disabled={isPending(c.id)}
						onclick={() => doAction(c.id, "stop", undefined, c.worker_id)}
					>
						{#if pendingAction(c.id) === "stop"}
							<LoaderCircle class="size-3 animate-spin" />
						{:else}
							<SquareIcon class="size-3" />
						{/if}
					</Button>
				{:else}
					<Button
						variant="ghost"
						size="icon"
						class="size-7"
						disabled={isPending(c.id)}
						onclick={() => doAction(c.id, "start", undefined, c.worker_id)}
					>
						{#if pendingAction(c.id) === "start"}
							<LoaderCircle class="size-3 animate-spin" />
						{:else}
							<PlayIcon class="size-3" />
						{/if}
					</Button>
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
