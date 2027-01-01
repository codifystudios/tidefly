<script lang="ts">
import { createMutation, createQuery, useQueryClient } from "@tanstack/svelte-query";

import { servicesApi } from "#lib/api/v1/manifest/index.ts";
import { systemApi } from "#lib/api/v1/system/index.ts";
import { Button } from "#lib/components/ui/button/index.ts";
import { Input } from "#lib/components/ui/input/index.ts";
import { Label } from "#lib/components/ui/label/index.ts";

let { serviceId }: { serviceId: string } = $props();

const qc = useQueryClient();
const serviceQuery = createQuery(() => ({
	queryKey: ["manifest", serviceId],
	queryFn: () => servicesApi.get(serviceId),
	staleTime: 0,
	refetchOnMount: "always" as const,
	refetchInterval: 3000,
}));
const systemQuery = createQuery(() => ({
	queryKey: ["system-info"],
	queryFn: () => systemApi.info(),
}));

const service = $derived(serviceQuery.data?.service);
const manifest = $derived(service?.manifest_json ? JSON.parse(service.manifest_json) : null);
const exposed = $derived(manifest?.spec?.expose);
// A closed service remembers how it was exposed.
const labels = $derived(manifest?.metadata?.labels ?? {});
const base = $derived(systemQuery.data?.base_domain);
const suggested = $derived(base && service ? `${service.name}.${base}` : "");

let protocol = $state<"http" | "tcp" | "mysql" | null>(null);
let port = $state("");
let domain = $state("");
let error = $state<string | null>(null);
// null until edited: then the field shows what is saved.
let allowText = $state<string | null>(null);
// What was last asked for, until the service shows it.
let asked = $state<boolean | null>(null);

const chosenProtocol = $derived(
	protocol ?? (labels["tidefly.expose.protocol"] as "tcp" | "mysql" | undefined) ?? "http"
);
// A database has a gateway of its own, which takes a moment to open and close.
const database = $derived(serviceQuery.data?.database);
const databaseStates: Record<string, string> = {
	closing: "Closing…",
	waiting_certificate:
		"Waiting for the certificate. The domain has to point to this server; nothing listens until then.",
	starting: "Starting the gateway…",
	database_down: "The database does not answer yet.",
	database_without_tls: "This database offers no TLS, so nobody can connect. Use a newer version.",
	database_unverified:
		"Closed until the certificate of the database is read in its container. The database has to run, offer TLS and have openssl.",
	database_untrusted:
		"The database shows another certificate than before, so nobody can connect. It is read again.",
	agent_outdated: "Closed until the agent of this worker is updated.",
	failed: "The gateway could not be started. It is tried again.",
};
const rememberedPort = $derived(Number(labels["tidefly.expose.port"] ?? 0));
// A closed service remembers its list too.
const savedAllow = $derived(
	exposed
		? (exposed.allow ?? []).join(", ")
		: (labels["tidefly.expose.allow"] ?? "").replaceAll(",", ", ")
);
const allow = $derived((allowText ?? savedAllow).split(/[\s,]+/).filter(Boolean));
const pending = $derived(asked !== null && asked !== !!exposed && service?.status !== "failed");

const mutation = createMutation(() => ({
	mutationFn: (enabled: boolean) =>
		servicesApi.setExpose(
			serviceId,
			enabled && exposed
				? { enabled, allow }
				: enabled
					? {
							enabled,
							protocol: chosenProtocol,
							port: Number(port) || undefined,
							domain: domain.trim() || undefined,
							allow,
						}
					: { enabled }
		),
	onMutate: () => {
		error = null;
	},
	onSuccess: (_, enabled) => {
		asked = enabled;
		if (!enabled) allowText = null;
		void qc.invalidateQueries({ queryKey: ["manifest", serviceId] });
	},
	onError: (e: unknown) => {
		error = e instanceof Error ? e.message : "Failed";
	},
}));
</script>

<div class="max-w-2xl mx-auto bg-card border rounded-xl overflow-hidden">
	<div class="px-4 py-3 border-b">
		<h2 class="text-sm font-medium">Access from outside</h2>
	</div>

	<div class="p-4 space-y-3">
		{#if !service}
			<p class="text-sm text-muted-foreground">
				{serviceQuery.isError ? "The service could not be loaded" : "Loading…"}
			</p>
		{:else if exposed}
			{#if exposed.protocol === "mysql"}
				{#if database?.address}
					<p class="text-sm">
						{database.state === "open" ? "Reachable at" : "Address"}
						<span class="font-mono">{database.address}</span> (connect with TLS)
					</p>
				{/if}
				{#if database?.state !== "open"}
					<p class="text-sm text-muted-foreground">
						{database ? databaseStates[database.state] : "Opening…"}
					</p>
				{/if}
			{:else}
				<p class="text-sm">
					Reachable at <span class="font-mono">{service.public_url}</span>
					{#if exposed.protocol === "tcp"}(connect with TLS){/if}
				</p>
			{/if}
			<form
				class="flex items-end gap-2"
				onsubmit={(e) => {
					e.preventDefault();
					mutation.mutate(true);
				}}
			>
				<div class="flex-1 space-y-1">
					<Label for="expose-allow">Allowed addresses</Label>
					<Input
						id="expose-allow"
						bind:value={() => allowText ?? savedAllow, (v) => (allowText = v)}
						placeholder="Everyone"
					/>
				</div>
				<Button type="submit" variant="outline" size="sm" disabled={mutation.isPending || pending}>
					Save
				</Button>
			</form>
			<Button
				variant="destructive"
				size="sm"
				disabled={mutation.isPending || pending}
				onclick={() => mutation.mutate(false)}
			>
				Close access
			</Button>
		{:else}
			<form
				class="space-y-3"
				onsubmit={(e) => {
					e.preventDefault();
					mutation.mutate(true);
				}}
			>
				<p class="text-sm text-muted-foreground">
					{database?.state === "closing" ? "Closing…" : "Not reachable from outside."}
				</p>
				<div class="flex gap-2">
					{#each
						[
							["http", "Web (HTTPS)"],
							["tcp", "Other (TCP over TLS)"],
							["mysql", "MySQL / MariaDB"],
						] as [value, label] (value)
					}
						<Button
							type="button"
							size="sm"
							variant={chosenProtocol === value ? "default" : "outline"}
							onclick={() => (protocol = value as "http" | "tcp" | "mysql")}
						>
							{label}
						</Button>
					{/each}
				</div>
				{#if chosenProtocol === "mysql"}
					<p class="text-sm text-muted-foreground">On a worker the database restarts once.</p>
				{/if}
				<div class="grid gap-3 sm:grid-cols-2">
					<div class="space-y-1">
						<Label for="expose-port">Container port</Label>
						<Input
							id="expose-port"
							type="number"
							min="1"
							max="65535"
							bind:value={port}
							placeholder={rememberedPort ? String(rememberedPort) : "From the image"}
						/>
					</div>
					<div class="space-y-1">
						<Label for="expose-domain">Domain</Label>
						<Input id="expose-domain" bind:value={domain} placeholder={suggested} />
					</div>
				</div>
				<div class="space-y-1">
					<Label for="expose-allow">Allowed addresses (optional)</Label>
					<Input
						id="expose-allow"
						bind:value={() => allowText ?? savedAllow, (v) => (allowText = v)}
						placeholder="Everyone, or for example 203.0.113.7, 2001:db8::/32"
					/>
				</div>
				{#if chosenProtocol !== "http"}
					<p class="text-xs text-amber-400">
						Anyone who knows the name can connect: make sure the service asks for a password.
					</p>
				{/if}
				<Button
					type="submit"
					size="sm"
					disabled={mutation.isPending || pending || (!domain.trim() && !suggested)}
				>
					Expose
				</Button>
				<p class="text-xs text-muted-foreground">Exposing replaces the containers once.</p>
			</form>
		{/if}

		{#if pending}
			<p class="text-xs text-muted-foreground">
				Applying… Replaced containers show up in the
				<a class="text-primary hover:underline" href="/dashboard/containers">container list</a>.
			</p>
		{/if}
		{#if service?.status === "failed" && service.last_error}
			<p class="text-xs text-destructive">{service.last_error}</p>
		{/if}
		{#if error}
			<p class="text-xs text-destructive">{error}</p>
		{/if}
	</div>
</div>
