import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { Link } from "react-router";

import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { servicesApi } from "@/lib/api/v1/manifest/index.ts";
import { systemApi } from "@/lib/api/v1/system/index.ts";

type Protocol = "http" | "tcp" | "mysql";

// A database has a gateway of its own, which takes a moment to open and close.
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

const protocols: { value: Protocol; label: string }[] = [
	{ value: "http", label: "Web (HTTPS)" },
	{ value: "tcp", label: "Other (TCP over TLS)" },
	{ value: "mysql", label: "MySQL / MariaDB" },
];

export function Exposure({ serviceId }: { serviceId: string }) {
	const queries = useQueryClient();
	const query = useQuery({
		queryKey: ["manifest", serviceId],
		queryFn: () => servicesApi.get(serviceId),
		staleTime: 0,
		refetchOnMount: "always",
		refetchInterval: 3000,
	});
	const system = useQuery({ queryKey: ["system-info"], queryFn: () => systemApi.info() });

	const service = query.data?.service;
	const database = query.data?.database;
	const manifest = service?.manifest_json ? JSON.parse(service.manifest_json) : null;
	const exposed = manifest?.spec?.expose;
	// A closed service remembers how it was exposed.
	const labels: Record<string, string> = manifest?.metadata?.labels ?? {};
	const base = system.data?.base_domain;
	const suggested = base && service ? `${service.name}.${base}` : "";

	const [protocol, setProtocol] = useState<Protocol | null>(null);
	const [port, setPort] = useState("");
	const [domain, setDomain] = useState("");
	// null until edited: then the field shows what is saved.
	const [allowText, setAllowText] = useState<string | null>(null);

	const chosen = protocol ?? (labels["tidefly.expose.protocol"] as Protocol | undefined) ?? "http";
	const rememberedPort = Number(labels["tidefly.expose.port"] ?? 0);
	// A closed service remembers its list too.
	const savedAllow: string = exposed
		? (exposed.allow ?? []).join(", ")
		: (labels["tidefly.expose.allow"] ?? "").replaceAll(",", ", ");
	const allow = (allowText ?? savedAllow).split(/[\s,]+/).filter(Boolean);

	const change = useMutation({
		mutationFn: (enabled: boolean) =>
			servicesApi.setExpose(
				serviceId,
				!enabled
					? { enabled }
					: exposed
						? { enabled, allow }
						: {
								enabled,
								protocol: chosen,
								port: Number(port) || undefined,
								domain: domain.trim() || undefined,
								allow,
							}
			),
		onSuccess: (_, enabled) => {
			if (!enabled) setAllowText(null);
			void queries.invalidateQueries({ queryKey: ["manifest", serviceId] });
		},
	});
	// What was last asked for, until the service shows it.
	const asked = change.isSuccess ? change.variables : null;
	const pending = asked !== null && asked !== !!exposed && service?.status !== "failed";
	const busy = change.isPending || pending;

	const open = (e: FormEvent) => {
		e.preventDefault();
		change.mutate(true);
	};

	const allowField = (placeholder: string, label: string) => (
		<div className="flex-1 space-y-1">
			<Label htmlFor="expose-allow">{label}</Label>
			<Input
				id="expose-allow"
				value={allowText ?? savedAllow}
				placeholder={placeholder}
				onChange={(e) => setAllowText(e.target.value)}
			/>
		</div>
	);

	return (
		<Panel title="Access from outside" className="mx-auto max-w-2xl">
			{!service ? (
				<p className="text-muted-foreground">
					{query.isError ? "The service could not be loaded" : "Loading…"}
				</p>
			) : exposed ? (
				<>
					{exposed.protocol === "mysql" ? (
						<>
							{database?.address && (
								<p>
									{database.state === "open" ? "Reachable at" : "Address"}{" "}
									<span className="font-mono">{database.address}</span> (connect with TLS)
								</p>
							)}
							{database?.state !== "open" && (
								<p className="text-muted-foreground">
									{database ? databaseStates[database.state] : "Opening…"}
								</p>
							)}
						</>
					) : (
						<p>
							Reachable at <span className="font-mono">{service.public_url}</span>
							{exposed.protocol === "tcp" && " (connect with TLS)"}
						</p>
					)}
					<form className="flex items-end gap-2" onSubmit={open}>
						{allowField("Everyone", "Allowed addresses")}
						<Button type="submit" variant="outline" disabled={busy}>
							Save
						</Button>
					</form>
					<Button variant="destructive" disabled={busy} onClick={() => change.mutate(false)}>
						Close access
					</Button>
				</>
			) : (
				<form className="space-y-3" onSubmit={open}>
					<p className="text-muted-foreground">
						{database?.state === "closing" ? "Closing…" : "Not reachable from outside."}
					</p>
					<div className="flex flex-wrap gap-2">
						{protocols.map((p) => (
							<Button
								key={p.value}
								type="button"
								variant={chosen === p.value ? "default" : "outline"}
								aria-pressed={chosen === p.value}
								onClick={() => setProtocol(p.value)}
							>
								{p.label}
							</Button>
						))}
					</div>
					{chosen === "mysql" && (
						<p className="text-muted-foreground">On a worker the database restarts once.</p>
					)}
					<div className="grid gap-3 sm:grid-cols-2">
						<div className="space-y-1">
							<Label htmlFor="expose-port">Container port</Label>
							<Input
								id="expose-port"
								type="number"
								min="1"
								max="65535"
								value={port}
								placeholder={rememberedPort ? String(rememberedPort) : "From the image"}
								onChange={(e) => setPort(e.target.value)}
							/>
						</div>
						<div className="space-y-1">
							<Label htmlFor="expose-domain">Domain</Label>
							<Input
								id="expose-domain"
								value={domain}
								placeholder={suggested}
								onChange={(e) => setDomain(e.target.value)}
							/>
						</div>
					</div>
					{allowField(
						"Everyone, or for example 203.0.113.7, 2001:db8::/32",
						"Allowed addresses (optional)"
					)}
					{chosen !== "http" && (
						<p className="text-warning">
							Anyone who knows the name can connect: make sure the service asks for a password.
						</p>
					)}
					<Button type="submit" disabled={busy || (!domain.trim() && !suggested)}>
						Expose
					</Button>
					<p className="text-muted-foreground">Exposing replaces the containers once.</p>
				</form>
			)}
			{pending && (
				<p className="text-muted-foreground">
					Applying… Replaced containers show up in the{" "}
					<Link className="text-primary hover:underline" to="/dashboard/containers">
						container list
					</Link>
					.
				</p>
			)}
			{service?.status === "failed" && service.last_error && (
				<p className="text-destructive">{service.last_error}</p>
			)}
			{change.error && <p className="text-destructive">{change.error.message}</p>}
		</Panel>
	);
}
