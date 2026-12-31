<script lang="ts">
import { goto } from "$app/navigation";
import {
	BoxIcon,
	ChevronLeftIcon,
	ChevronRightIcon,
	FileCodeIcon,
	GitBranchIcon,
	LayersIcon,
	RocketIcon,
} from "@lucide/svelte";
import { createQuery, useQueryClient } from "@tanstack/svelte-query";
import type { Component } from "svelte";

import { agentApi } from "#lib/api/v1/agent/index.ts";
import { servicesApi } from "#lib/api/v1/manifest/index.ts";
import { systemApi } from "#lib/api/v1/system/index.ts";
import type { ServiceCreateRequest } from "#lib/api/v1/types/manifest.ts";
import LimitsNotice from "#lib/components/LimitsNotice.svelte";
import { Button } from "#lib/components/ui/button/index.ts";
import { Input } from "#lib/components/ui/input/index.ts";
import { Label } from "#lib/components/ui/label/index.ts";

import DeployConfigStep from "./deploy/DeployConfigStep.svelte";
import DeployGitStep from "./deploy/DeployGitStep.svelte";
import DeployServerStep from "./deploy/DeployServerStep.svelte";
import type { SelectedRepo } from "./deploy/types.ts";

const qc = useQueryClient();

// ── Source types ──────────────────────────────────────────────────────────────
type SourceType = "image" | "git" | "dockerfile" | "compose";

const sources: { type: SourceType; label: string; desc: string; icon: Component }[] = [
	{
		type: "image",
		label: "Container Image",
		desc: "Deploy any public or private OCI image",
		icon: BoxIcon,
	},
	{
		type: "git",
		label: "Git Repository",
		desc: "Clone from GitHub, GitLab, Gitea or Bitbucket",
		icon: GitBranchIcon,
	},
	{
		type: "dockerfile",
		label: "Dockerfile",
		desc: "Build from an inline Dockerfile",
		icon: FileCodeIcon,
	},
	{
		type: "compose",
		label: "Docker Compose",
		desc: "Deploy a multi-service Compose stack",
		icon: LayersIcon,
	},
];

// ── State ─────────────────────────────────────────────────────────────────────
type Step = 1 | 2 | 3 | 4 | 5;
let step = $state<Step>(1);
let sourceType = $state<SourceType | null>(null);

// Source-specific
let image = $state("");
let gitIntegrationId = $state<string | null>(null);
let gitRepo = $state<SelectedRepo | null>(null);
let gitBranch = $state("");
let dockerfile = $state(
	"FROM nginx:alpine\nRUN echo '<h1>Hello from Tidefly!</h1>' > /usr/share/nginx/html/index.html\nEXPOSE 80"
);
let compose = $state(
	'manifest:\n  app:\n    image: nginx:alpine\n    ports:\n      - "8080:80"\n    restart: unless-stopped'
);

// Config (step 3)
let projectId = $state("");
let serviceName = $state("");
let expose = $state(false);
let port = $state("");
let domain = $state("");

// Server (step 4)
let workerId = $state<string | null>(null);

// Deploy
let deploying = $state(false);
let deployError = $state<string | null>(null);
let deploySuccess = $state(false);

// ── Queries ───────────────────────────────────────────────────────────────────

const workersQuery = createQuery(() => ({
	queryKey: ["workers"],
	queryFn: () => agentApi.listWorkers(),
	staleTime: 30_000,
}));

// ── Derived ───────────────────────────────────────────────────────────────────
const connectedWorkers = $derived(
	(workersQuery.data ?? []).filter((w) => w.status === "connected")
);
const hasWorkers = $derived(connectedWorkers.length > 0);

const systemQuery = createQuery(() => ({
	queryKey: ["system-info"],
	queryFn: () => systemApi.info(),
}));
const target = $derived(connectedWorkers.find((w) => w.id === workerId));
const missingLimits = $derived(target ? target.missing_limits : systemQuery.data?.missing_limits);

const configValid = $derived(
	projectId.length > 0 &&
		serviceName.trim().length > 0 &&
		(!expose || (port !== "" && port !== "0" && parseInt(port, 10) > 0))
);

// The name is filled in once the image is complete, not while it is typed.
function configureImage() {
	if (!serviceName) {
		const base = image.trim().split("/").pop()?.split(/[:@]/)[0] ?? "";
		serviceName = base.toLowerCase().replace(/[^a-z0-9-]/g, "-");
	}
	step = 3;
}

// ── Actions ───────────────────────────────────────────────────────────────────
function selectSource(type: SourceType) {
	sourceType = type;
	step = 2;
}

async function handleDeploy() {
	if (deploying) return;
	deploying = true;
	deployError = null;

	try {
		const payload: ServiceCreateRequest = {
			name: serviceName.trim(),
			project_id: projectId,
			expose,
			port: expose && port ? parseInt(port, 10) : undefined,
			domain: domain.trim() || undefined,
		};

		if (sourceType === "image") payload.image = image.trim();
		else if (sourceType === "git") {
			payload.git_url = gitRepo?.cloneUrl;
			payload.branch = gitBranch;
			payload.git_integration_id = gitIntegrationId ?? undefined;
		} else if (sourceType === "dockerfile") payload.dockerfile = dockerfile.trim();
		else if (sourceType === "compose") {
			payload.compose = compose.trim();
			payload.stack_name = serviceName.trim();
		}

		if (workerId) payload.worker_id = workerId;

		await servicesApi.create(payload);
		deploySuccess = true;
		step = 5;
		await qc.invalidateQueries({ queryKey: ["manifest"] });
		await qc.invalidateQueries({ queryKey: ["containers"] });
	} catch (e) {
		deployError = String(e);
		deploying = false;
	}
}

function reset() {
	step = 1;
	sourceType = null;
	image = "";
	gitIntegrationId = null;
	gitRepo = null;
	gitBranch = "";
	projectId = "";
	serviceName = "";
	expose = false;
	port = "";
	domain = "";
	workerId = null;
	deploying = false;
	deployError = null;
	deploySuccess = false;
}

function backToStep2() {
	step = 2;
}
function backToStep1() {
	step = 1;
	sourceType = null;
	gitIntegrationId = null;
	gitRepo = null;
}
</script>

<div class="min-h-[calc(100vh-8rem)] flex flex-col items-center pt-12 pb-16 px-4">
	<div class="w-full max-w-2xl space-y-6">
		<!-- Header -->
		<div>
			<h1 class="text-xl font-semibold">Deploy a Service</h1>
			<p class="text-sm text-muted-foreground mt-1">
				Choose a source and Tidefly handles the rest.
			</p>
		</div>

		<!-- ── STEP 1: Source ── -->
		{#if step === 1}
			<div class="grid gap-3">
				{#each sources as src (src.type)}
					{@const Icon = src.icon}
					<button
						onclick={() => selectSource(src.type)}
						class="bg-card border rounded-xl p-4 text-left hover:border-primary/60 hover:bg-muted/30 transition-all flex items-center gap-4 group w-full"
					>
						<span
							class="size-10 rounded-lg bg-muted flex items-center justify-center shrink-0 group-hover:bg-primary/10 transition-colors"
						>
							<Icon
								class="size-5 text-muted-foreground group-hover:text-primary transition-colors"
							/>
						</span>
						<span class="flex-1 min-w-0">
							<span class="block text-sm font-medium">{src.label}</span>
							<span class="block text-xs text-muted-foreground mt-0.5">{src.desc}</span>
						</span>
						<ChevronRightIcon
							class="size-4 text-muted-foreground group-hover:text-foreground transition-colors shrink-0"
						/>
					</button>
				{/each}
			</div>

			<!-- ── STEP 2: Image ── -->
		{:else if step === 2 && sourceType === "image"}
			<div class="bg-card border rounded-xl p-6 space-y-4">
				<div>
					<h2 class="font-semibold">Container Image</h2>
					<p class="text-sm text-muted-foreground mt-0.5">Enter any OCI image reference.</p>
				</div>
				<div class="space-y-1.5">
					<Label for="img">Image <span class="text-destructive">*</span></Label>
					<Input
						id="img"
						bind:value={image}
						placeholder="nginx:alpine or ghcr.io/myorg/myapp:latest"
						class="font-mono text-sm"
					/>
					<p class="text-xs text-muted-foreground">Docker Hub, GHCR, ECR — any registry works</p>
				</div>
			</div>
			<div class="flex justify-between">
				<Button variant="outline" onclick={backToStep1}>
					<ChevronLeftIcon class="size-3.5 mr-1.5" /> Back
				</Button>
				<Button onclick={configureImage} disabled={!image.trim()}>
					Continue <ChevronRightIcon class="size-3.5 ml-1.5" />
				</Button>
			</div>

			<!-- ── STEP 2: Git ── -->
		{:else if step === 2 && sourceType === "git"}
			<DeployGitStep bind:gitIntegrationId bind:gitRepo bind:gitBranch bind:serviceName />
			<div class="flex justify-between">
				<Button variant="outline" onclick={backToStep1}>
					<ChevronLeftIcon class="size-3.5 mr-1.5" /> Back
				</Button>
				<Button onclick={() => (step = 3)} disabled={!gitRepo || !gitBranch}>
					Continue <ChevronRightIcon class="size-3.5 ml-1.5" />
				</Button>
			</div>

			<!-- ── STEP 2: Dockerfile ── -->
		{:else if step === 2 && sourceType === "dockerfile"}
			<div class="bg-card border rounded-xl p-6 space-y-4">
				<div>
					<h2 class="font-semibold">Dockerfile</h2>
					<p class="text-sm text-muted-foreground mt-0.5">
						Paste or write your Dockerfile. Tidefly builds and deploys it.
					</p>
				</div>
				<textarea
					bind:value={dockerfile}
					rows={16}
					spellcheck="false"
					class="border-input bg-black/80 text-green-400 font-mono w-full rounded-xl border px-4 py-3 text-xs shadow-sm resize-none focus:outline-none focus:ring-1 focus:ring-ring"
				>
				</textarea>
			</div>
			<div class="flex justify-between">
				<Button variant="outline" onclick={backToStep1}>
					<ChevronLeftIcon class="size-3.5 mr-1.5" /> Back
				</Button>
				<Button onclick={() => (step = 3)} disabled={!dockerfile.trim()}>
					Continue <ChevronRightIcon class="size-3.5 ml-1.5" />
				</Button>
			</div>

			<!-- ── STEP 2: Compose ── -->
		{:else if step === 2 && sourceType === "compose"}
			<div class="bg-card border rounded-xl p-6 space-y-4">
				<div>
					<h2 class="font-semibold">docker-compose.yml</h2>
					<p class="text-sm text-muted-foreground mt-0.5">
						Paste your Compose file. Each service becomes a Tidefly service.
					</p>
				</div>
				<textarea
					bind:value={compose}
					rows={16}
					spellcheck="false"
					class="border-input bg-black/80 text-green-400 font-mono w-full rounded-xl border px-4 py-3 text-xs shadow-sm resize-none focus:outline-none focus:ring-1 focus:ring-ring"
				>
				</textarea>
			</div>
			<div class="flex justify-between">
				<Button variant="outline" onclick={backToStep1}>
					<ChevronLeftIcon class="size-3.5 mr-1.5" /> Back
				</Button>
				<Button onclick={() => (step = 3)} disabled={!compose.trim()}>
					Continue <ChevronRightIcon class="size-3.5 ml-1.5" />
				</Button>
			</div>

			<!-- ── STEP 3: Config ── -->
		{:else if step === 3}
			<DeployConfigStep bind:projectId bind:serviceName bind:expose bind:port bind:domain />
			{#if !hasWorkers}
				<LimitsNotice missing={missingLimits} subject="The Plane" />
			{/if}
			<div class="flex justify-between">
				<Button variant="outline" onclick={backToStep2}>
					<ChevronLeftIcon class="size-3.5 mr-1.5" /> Back
				</Button>
				{#if hasWorkers}
					<Button onclick={() => (step = 4)} disabled={!configValid}>
						Continue <ChevronRightIcon class="size-3.5 ml-1.5" />
					</Button>
				{:else}
					<Button onclick={handleDeploy} disabled={!configValid || deploying}>
						{#if deploying}
							<span class="animate-pulse">Deploying…</span>
						{:else}
							<RocketIcon class="size-3.5 mr-1.5" /> Deploy
						{/if}
					</Button>
				{/if}
			</div>
			{#if deployError}
				<div
					class="bg-destructive/10 border border-destructive/30 text-destructive rounded-xl px-4 py-3 text-sm"
				>
					{deployError}
				</div>
			{/if}

			<!-- ── STEP 4: Server ── -->
		{:else if step === 4}
			<DeployServerStep bind:workerId workers={connectedWorkers} />
			<LimitsNotice missing={missingLimits} subject={target?.name ?? "The Plane"} />
			<div class="flex justify-between">
				<Button variant="outline" onclick={() => (step = 3)}>
					<ChevronLeftIcon class="size-3.5 mr-1.5" /> Back
				</Button>
				<Button onclick={handleDeploy} disabled={deploying}>
					{#if deploying}
						<span class="animate-pulse">Deploying…</span>
					{:else}
						<RocketIcon class="size-3.5 mr-1.5" /> Deploy
					{/if}
				</Button>
			</div>
			{#if deployError}
				<div
					class="bg-destructive/10 border border-destructive/30 text-destructive rounded-xl px-4 py-3 text-sm"
				>
					{deployError}
				</div>
			{/if}

			<!-- ── STEP 5: Success ── -->
		{:else if step === 5}
			<div class="bg-card border rounded-xl p-10 text-center space-y-4">
				<div class="size-14 rounded-full bg-green-500/10 flex items-center justify-center mx-auto">
					<RocketIcon class="size-7 text-green-500" />
				</div>
				<div>
					<h2 class="font-semibold text-lg">Service deployed</h2>
					<p class="text-sm text-muted-foreground mt-1">
						<strong>{serviceName}</strong> is being started. It will be ready in a moment.
					</p>
				</div>
				<div class="flex gap-3 justify-center flex-wrap">
					<Button variant="outline" onclick={reset}>Deploy another</Button>
					<Button onclick={() => goto("/dashboard/containers")}>
						<RocketIcon class="size-3.5 mr-1.5" /> View services
					</Button>
				</div>
			</div>
		{/if}
	</div>
</div>
