<script lang="ts">
import { CheckIcon, CircleIcon, GlobeIcon } from "@lucide/svelte";
import { createQuery } from "@tanstack/svelte-query";
import { getContext } from "svelte";

import type { DashboardOverview } from "#lib/api/v1/types/dashboard.ts";
import { Input } from "#lib/components/ui/input/index.ts";
import { Label } from "#lib/components/ui/label/index.ts";
import { auth } from "#lib/features/auth/auth.svelte.ts";
import { dashboardQueries } from "#lib/queries/dashboard.ts";

let {
	projectId = $bindable(),
	serviceName = $bindable(),
	expose = $bindable(),
	port = $bindable(),
	domain = $bindable(),
}: {
	projectId: string;
	serviceName: string;
	expose: boolean;
	port: string;
	domain: string;
} = $props();

const ctx = getContext<{ data: DashboardOverview | undefined }>("dashboard");
const dashboardQuery = createQuery(() => ({ ...dashboardQueries.get(), enabled: !!auth.user }));

const isAdmin = $derived(auth.user?.role === "admin");
const visibleProjects = $derived(
	isAdmin
		? (ctx.data?.projects ?? [])
		: (ctx.data?.projects ?? []).filter((p) => auth.projectIds.includes(p.id))
);
</script>

<div class="bg-card border rounded-xl p-6 space-y-5">
	<div>
		<h2 class="font-semibold">Service Configuration</h2>
		<p class="text-sm text-muted-foreground mt-0.5">Name, project and network access.</p>
	</div>

	<!-- Project -->
	<div class="space-y-2">
		<Label>Project <span class="text-destructive">*</span></Label>
		{#if dashboardQuery.isPending}
			{#each Array(2) as _, i (i)}
				<div class="h-12 bg-muted rounded-xl animate-pulse"></div>
			{/each}
		{:else if visibleProjects.length === 0}
			<p class="text-sm text-muted-foreground">
				No projects.
				{#if isAdmin}
					<a href="/dashboard/projects/new" class="text-primary hover:underline">Create one →</a>
				{:else}
					An administrator can add you to one.
				{/if}
			</p>
		{:else}
			<div class="space-y-2">
				{#each visibleProjects as p (p.id)}
					<button
						onclick={() => (projectId = p.id)}
						class="w-full flex items-center gap-3 px-4 py-3 rounded-xl border-2 text-left transition-all {projectId ===
						p.id
							? 'border-primary bg-primary/5'
							: 'border-border hover:border-primary/40 hover:bg-muted/50'}"
					>
						<CircleIcon class="size-3 fill-current shrink-0" style="color: {p.color}" />
						<span class="flex-1 min-w-0">
							<span class="text-sm font-medium block">{p.name}</span>
							<span class="text-xs text-muted-foreground font-mono">{p.network_name}</span>
						</span>
						{#if projectId === p.id}<CheckIcon class="size-4 text-primary shrink-0" />{/if}
					</button>
				{/each}
			</div>
		{/if}
	</div>

	<!-- Name -->
	<div class="space-y-1.5">
		<Label for="svc-name">Service Name <span class="text-destructive">*</span></Label>
		<Input id="svc-name" bind:value={serviceName} placeholder="my-service" />
		<p class="text-xs text-muted-foreground">Lowercase letters, numbers and hyphens only</p>
	</div>

	<!-- Expose -->
	<button
		onclick={() => {
			expose = !expose;
			if (!expose) {
				port = "";
				domain = "";
			}
		}}
		class="w-full flex items-center gap-3 px-4 py-3 rounded-xl border-2 text-left transition-all {expose
			? 'border-primary bg-primary/5'
			: 'border-border hover:border-primary/40'}"
	>
		<span
			class="size-8 rounded-lg flex items-center justify-center shrink-0 {expose
				? 'bg-primary text-primary-foreground'
				: 'bg-muted text-muted-foreground'}"
		>
			<GlobeIcon class="size-4" />
		</span>
		<span class="flex-1">
			<span class="text-sm font-medium block">Expose via Traefik</span>
			<span class="text-xs text-muted-foreground">
				Create a public HTTPS route for this service
			</span>
		</span>
		{#if expose}<CheckIcon class="size-4 text-primary shrink-0" />{/if}
	</button>
	{#if expose}
		<div class="grid grid-cols-2 gap-4">
			<div class="space-y-1.5">
				<Label for="svc-port">Container Port <span class="text-destructive">*</span></Label>
				<Input id="svc-port" bind:value={port} placeholder="8080" type="number" />
				<p class="text-xs text-muted-foreground">Port your app listens on</p>
			</div>
			<div class="space-y-1.5">
				<Label for="svc-domain">
					Custom Domain <span class="text-muted-foreground text-xs">(optional)</span>
				</Label>
				<Input id="svc-domain" bind:value={domain} placeholder="myapp.example.com" />
			</div>
		</div>
	{/if}
</div>
