import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { adminApi } from "@/lib/api/v1/admin/index.ts";

import { Check } from "./check.tsx";
import { useSaveSettings, type Settings } from "./use-settings.ts";

export function General({ settings }: { settings: Settings }) {
	const save = useSaveSettings();
	const [name, setName] = useState(settings.instance_name ?? "");
	const [domain, setDomain] = useState(settings.traefik_base_domain ?? "");
	const check = useMutation({
		mutationFn: (d: string) => adminApi.checkDomain(d),
		onError: (error) => toast.error(error.message),
	});
	const checked = check.variables === domain ? check.data : undefined;

	return (
		<div className="space-y-4">
			<Panel title="General">
				<form
					className="space-y-3"
					onSubmit={(e) => {
						e.preventDefault();
						save.mutate({ instance_name: name, traefik_base_domain: domain.trim() });
					}}
				>
					<div className="space-y-1">
						<Label htmlFor="instance-name">Instance Name</Label>
						<Input
							id="instance-name"
							placeholder="My Tidefly"
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
						<p className="text-muted-foreground">Displayed in the UI and outgoing emails</p>
					</div>
					<div className="space-y-1">
						<Label htmlFor="base-domain">Base Domain</Label>
						<Input
							id="base-domain"
							placeholder="apps.example.com"
							value={domain}
							onChange={(e) => setDomain(e.target.value)}
						/>
						<p className="text-muted-foreground">
							Services get names under this domain. Create one wildcard DNS record
							*.apps.example.com for the server. Empty keeps the domain of the installation, the
							dashboard stays where it is.
						</p>
					</div>
					{checked && (
						<output className={`block ${checked.ok ? "text-success" : "text-warning"}`}>
							{checked.ok
								? `Names under the domain point to ${checked.addresses?.join(", ")}.`
								: checked.addresses?.length
									? `Names point to ${checked.addresses.join(", ")}, the dashboard to ${checked.expected?.join(", ")}.`
									: "Names under the domain do not resolve yet."}
						</output>
					)}
					<div className="flex justify-between">
						<Button
							type="button"
							variant="outline"
							disabled={!domain || check.isPending}
							onClick={() => check.mutate(domain)}
						>
							Check DNS
						</Button>
						<Button type="submit" disabled={save.isPending}>
							Save Changes
						</Button>
					</div>
				</form>
			</Panel>
			<Panel title="Access">
				<Check
					label="Enable API reference"
					checked={settings.api_docs_enabled ?? false}
					onChange={(api_docs_enabled) => save.mutate({ api_docs_enabled })}
				>
					For signed-in users at{" "}
					<a className="underline" href="/docs" target="_blank" rel="noreferrer">
						/docs
					</a>
					.
				</Check>
				<Check
					label="Enable Traefik Dashboard"
					checked={settings.traefik_dashboard_enabled ?? false}
					onChange={(traefik_dashboard_enabled) => save.mutate({ traefik_dashboard_enabled })}
				>
					Traefik's routing dashboard for administrators, at{" "}
					<a className="underline" href="/traefik/dashboard/" target="_blank" rel="noreferrer">
						/traefik/dashboard/
					</a>{" "}
					on dashboard.&lt;domain&gt;. Needs Traefik enabled on the plane.
				</Check>
			</Panel>
		</div>
	);
}
