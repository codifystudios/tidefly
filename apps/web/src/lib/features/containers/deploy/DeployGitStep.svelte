<script lang="ts">
import { SiBitbucket, SiGitea, SiGithub, SiGitlab } from "@icons-pack/svelte-simple-icons";
import {
	CheckIcon,
	ChevronRightIcon,
	CodeIcon,
	GitBranchIcon,
	LockIcon,
	SearchIcon,
} from "@lucide/svelte";
import { createQuery } from "@tanstack/svelte-query";
import type { Component } from "svelte";

import { gitApi } from "#lib/api/v1/git/index.ts";
import type { GitBranch, GitRepository } from "#lib/api/v1/types/git.ts";
import { providerMeta } from "#lib/api/v1/types/git.ts";
import { Input } from "#lib/components/ui/input/index.ts";

import type { SelectedRepo } from "./types.ts";

let {
	gitIntegrationId = $bindable(),
	gitRepo = $bindable(),
	gitBranch = $bindable(),
	serviceName = $bindable(),
}: {
	gitIntegrationId: string | null;
	gitRepo: SelectedRepo | null;
	gitBranch: string;
	serviceName: string;
} = $props();

let repoSearch = $state("");
let branchSearch = $state("");
let selectedOwner = $state("all");

const integrationsQuery = createQuery(() => ({
	queryKey: ["git-integrations"],
	queryFn: () => gitApi.list(),
}));
const reposQuery = createQuery(() => ({
	queryKey: ["git-repos", gitIntegrationId],
	queryFn: () => gitApi.listRepositories(gitIntegrationId ?? ""),
	enabled: !!gitIntegrationId,
	staleTime: 60_000,
}));
const branchesQuery = createQuery(() => ({
	queryKey: ["git-branches", gitIntegrationId, gitRepo?.owner, gitRepo?.name],
	queryFn: () =>
		gitApi.listBranches(gitIntegrationId ?? "", gitRepo?.owner ?? "", gitRepo?.name ?? ""),
	enabled: !!gitIntegrationId && !!gitRepo,
	staleTime: 30_000,
}));

const owners = $derived(
	[...new Set((reposQuery.data ?? []).map((r: GitRepository) => r.full_name.split("/")[0]))].sort()
);
const filteredRepos = $derived(
	(reposQuery.data ?? []).filter((r: GitRepository) => {
		const matchOwner = selectedOwner === "all" || r.full_name.startsWith(`${selectedOwner}/`);
		const matchSearch = !repoSearch || r.full_name.toLowerCase().includes(repoSearch.toLowerCase());
		return matchOwner && matchSearch;
	})
);
const filteredBranches = $derived(
	branchSearch
		? (branchesQuery.data ?? []).filter((b: GitBranch) =>
				b.name.toLowerCase().includes(branchSearch.toLowerCase())
			)
		: (branchesQuery.data ?? [])
);

function selectIntegration(id: string) {
	gitIntegrationId = id;
	gitRepo = null;
	gitBranch = "";
	repoSearch = "";
	branchSearch = "";
	selectedOwner = "all";
	serviceName = "";
}

function selectRepo(repo: GitRepository) {
	// The path names the repository; on GitLab the name is a title, and the
	// owner may be a group inside a group.
	const path = repo.full_name.split("/");
	gitRepo = {
		owner: path.slice(0, -1).join("/"),
		name: path[path.length - 1],
		fullName: repo.full_name,
		defaultBranch: repo.default_branch,
		cloneUrl: repo.clone_url,
		private: repo.private,
	};
	gitBranch = repo.default_branch;
	if (!serviceName) serviceName = repo.name.toLowerCase().replace(/[^a-z0-9-]/g, "-");
}

function providerIcon(provider: string): Component {
	const map: Record<string, Component> = {
		github: SiGithub,
		gitlab: SiGitlab,
		gitea: SiGitea,
		forgejo: SiGitea,
		bitbucket: SiBitbucket,
	};
	return map[provider] ?? GitBranchIcon;
}
</script>

<div class="space-y-4">
	<!-- Integration picker -->
	{#if !gitIntegrationId}
		<div class="bg-card border rounded-xl p-6 space-y-3">
			<h2 class="font-semibold">Select Git Integration</h2>
			{#if integrationsQuery.isPending}
				{#each Array(2) as _, i (i)}
					<div class="h-14 bg-muted rounded-xl animate-pulse"></div>
				{/each}
			{:else if (integrationsQuery.data ?? []).length === 0}
				<div class="text-center py-6">
					<p class="text-sm text-muted-foreground">No Git integrations connected.</p>
					<a href="/dashboard/git/new" class="text-sm text-primary hover:underline mt-1 block">
						Connect a provider →
					</a>
				</div>
			{:else}
				{#each integrationsQuery.data ?? [] as int (int.id)}
					{@const Icon = providerIcon(int.provider)}
					{@const meta = providerMeta[int.provider as keyof typeof providerMeta]}
					<button
						onclick={() => selectIntegration(int.id)}
						class="w-full flex items-center gap-3 px-4 py-3.5 rounded-xl border-2 text-left transition-all border-border hover:border-primary/40 hover:bg-muted/50"
					>
						<span class="size-8 rounded-lg bg-muted flex items-center justify-center shrink-0">
							<Icon class="size-4" style="color: {meta?.color ?? '#888'}" />
						</span>
						<span class="flex-1 min-w-0">
							<span class="text-sm font-medium block">{int.name}</span>
							<span class="text-xs text-muted-foreground capitalize">{int.provider}</span>
						</span>
						<ChevronRightIcon class="size-4 text-muted-foreground" />
					</button>
				{/each}
			{/if}
		</div>
		<!-- Repo picker -->
	{:else if !gitRepo}
		<div class="bg-card border rounded-xl p-6 space-y-3">
			<div class="flex items-center justify-between">
				<h2 class="font-semibold">Select Repository</h2>
				<button
					onclick={() => (gitIntegrationId = null)}
					class="text-xs text-muted-foreground hover:text-foreground"
				>
					← Change
				</button>
			</div>
			{#if owners.length > 1}
				<div class="flex gap-1.5 flex-wrap">
					{#each ["all", ...owners] as owner (owner)}
						<button
							onclick={() => (selectedOwner = owner)}
							class="px-2.5 py-1 rounded-md text-xs border transition-colors {selectedOwner ===
							owner
								? 'bg-primary text-primary-foreground border-primary'
								: 'bg-muted/50 border-border text-muted-foreground hover:border-primary/50'}"
						>
							{owner === "all" ? "All" : owner}
						</button>
					{/each}
				</div>
			{/if}
			<div class="relative">
				<SearchIcon
					class="absolute left-3 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground"
				/>
				<Input class="pl-9 text-sm" placeholder="Search repositories…" bind:value={repoSearch} />
			</div>
			<div class="border rounded-xl overflow-hidden max-h-72 overflow-y-auto">
				{#if reposQuery.isPending}
					{#each Array(4) as _, i (i)}
						<div class="px-4 py-3 border-b flex items-center gap-3 animate-pulse">
							<div class="size-3.5 bg-muted rounded-full"></div>
							<div class="h-3.5 bg-muted rounded w-40"></div>
						</div>
					{/each}
				{:else if filteredRepos.length === 0}
					<div class="px-4 py-6 text-center text-sm text-muted-foreground">
						No repositories found.
					</div>
				{:else}
					{#each filteredRepos as repo (repo.full_name)}
						<button
							onclick={() => selectRepo(repo)}
							class="w-full px-4 py-3 border-b last:border-0 flex items-center gap-3 hover:bg-muted/50 transition-colors text-left"
						>
							{#if repo.private}
								<LockIcon class="size-3 text-muted-foreground shrink-0" />
							{:else}
								<CodeIcon class="size-3 text-muted-foreground shrink-0" />
							{/if}
							<span class="text-sm flex-1 truncate">{repo.full_name}</span>
							<span class="text-xs text-muted-foreground font-mono">
								{repo.default_branch}
							</span>
						</button>
					{/each}
				{/if}
			</div>
		</div>
		<!-- Branch picker -->
	{:else}
		<div class="bg-card border rounded-xl p-6 space-y-3">
			<div class="flex items-center justify-between">
				<h2 class="font-semibold">Select Branch</h2>
				<button
					onclick={() => {
						gitRepo = null;
						gitBranch = "";
					}}
					class="text-xs text-muted-foreground hover:text-foreground"
				>
					← Change repo
				</button>
			</div>
			<div class="flex items-center gap-2 px-3 py-2.5 bg-muted/50 border rounded-lg text-sm">
				<CodeIcon class="size-3.5 text-muted-foreground shrink-0" />
				<span class="font-medium">{gitRepo.fullName}</span>
			</div>
			<div class="relative">
				<SearchIcon
					class="absolute left-3 top-1/2 -translate-y-1/2 size-3.5 text-muted-foreground"
				/>
				<Input class="pl-9 text-sm" placeholder="Search branches…" bind:value={branchSearch} />
			</div>
			<div class="border rounded-xl overflow-hidden max-h-64 overflow-y-auto">
				{#if branchesQuery.isPending}
					{#each Array(3) as _, i (i)}
						<div class="px-4 py-3 border-b animate-pulse">
							<div class="h-3.5 bg-muted rounded w-32"></div>
						</div>
					{/each}
				{:else if filteredBranches.length === 0}
					<div class="px-4 py-6 text-center text-sm text-muted-foreground">No branches found.</div>
				{:else}
					{#each filteredBranches as branch (branch.name)}
						<button
							onclick={() => (gitBranch = branch.name)}
							class="w-full px-4 py-3 border-b last:border-0 flex items-center gap-3 hover:bg-muted/50 transition-colors text-left {gitBranch ===
							branch.name
								? 'bg-primary/5'
								: ''}"
						>
							<GitBranchIcon class="size-3.5 text-muted-foreground shrink-0" />
							<span class="text-sm font-medium flex-1">{branch.name}</span>
							{#if branch.name === gitRepo.defaultBranch}
								<span class="text-xs text-muted-foreground bg-muted px-1.5 py-0.5 rounded">
									default
								</span>
							{/if}
							{#if branch.protected}<LockIcon class="size-3 text-muted-foreground" />{/if}
							{#if gitBranch === branch.name}<CheckIcon class="size-4 text-primary" />{/if}
						</button>
					{/each}
				{/if}
			</div>
		</div>
	{/if}
</div>
