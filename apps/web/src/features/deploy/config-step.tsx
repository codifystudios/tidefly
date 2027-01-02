import { useQuery } from "@tanstack/react-query";
import { Globe } from "lucide-react";
import { Link } from "react-router";

import { Dot, Option } from "@/components/option.tsx";
import { Panel } from "@/components/panel.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { systemApi } from "@/lib/api/v1/system/index.ts";
import type { DeployForm } from "@/lib/features/containers/deploy/request.ts";
import { useDashboard } from "@/providers/dashboard.ts";

type Props = { form: DeployForm; onChange: (next: Partial<DeployForm>) => void };

export function ConfigStep({ form, onChange }: Props) {
	const { projects, isAdmin } = useDashboard();
	const system = useQuery({ queryKey: ["system-info"], queryFn: () => systemApi.info() });
	// A Compose file names its own routes.
	const ownRoute = form.source !== "compose";
	const suggested =
		system.data?.base_domain && form.serviceName
			? `${form.serviceName.trim().toLowerCase()}.${system.data.base_domain}`
			: "";

	return (
		<Panel title="Service Configuration">
			<p className="font-medium">Project</p>
			{projects.length === 0 && (
				<p className="text-muted-foreground">
					No projects.{" "}
					{isAdmin ? (
						<Link to="/dashboard/projects/new" className="text-primary hover:underline">
							Create one
						</Link>
					) : (
						"An administrator can add you to one."
					)}
				</p>
			)}
			{projects.map((p) => (
				<Option
					key={p.id}
					selected={form.projectId === p.id}
					icon={<Dot color={p.color} />}
					title={p.name}
					description={p.network_name}
					onClick={() => onChange({ projectId: p.id })}
				/>
			))}

			<div className="space-y-1">
				<Label htmlFor="svc-name">Service Name</Label>
				<Input
					id="svc-name"
					placeholder="my-service"
					value={form.serviceName}
					onChange={(e) => onChange({ serviceName: e.target.value })}
				/>
				<p className="text-muted-foreground">Lowercase letters, numbers and hyphens only</p>
			</div>

			<Option
				selected={form.expose}
				icon={<Globe className="size-4" />}
				title="Expose via Traefik"
				description="Reach this service from outside, always with a certificate"
				onClick={() =>
					onChange(
						form.expose
							? { expose: false, port: "", domain: "", protocol: "http" }
							: { expose: true }
					)
				}
			/>
			{form.expose && (
				<>
					{ownRoute && (
						<div className="grid grid-cols-2 gap-2">
							<Option
								selected={form.protocol === "http"}
								title="Web (HTTPS)"
								description="Websites and APIs"
								onClick={() => onChange({ protocol: "http" })}
							/>
							<Option
								selected={form.protocol === "tcp"}
								title="Other (TCP over TLS)"
								description="Databases, caches, own protocols"
								onClick={() => onChange({ protocol: "tcp" })}
							/>
						</div>
					)}
					<div className="grid gap-3 sm:grid-cols-2">
						<div className="space-y-1">
							<Label htmlFor="svc-port">Container Port</Label>
							<Input
								id="svc-port"
								type="number"
								placeholder="8080"
								value={form.port}
								onChange={(e) => onChange({ port: e.target.value })}
							/>
						</div>
						<div className="space-y-1">
							<Label htmlFor="svc-domain">Domain{suggested && " (optional)"}</Label>
							<Input
								id="svc-domain"
								placeholder={suggested || "myapp.example.com"}
								value={form.domain}
								onChange={(e) => onChange({ domain: e.target.value })}
							/>
							{suggested && ownRoute && !form.domain && (
								<p className="text-muted-foreground">Left empty: {suggested}</p>
							)}
						</div>
					</div>
					{ownRoute && form.protocol === "tcp" && (
						<p className="text-warning">
							Clients connect to port 443 with TLS. Anyone who knows the name can connect: make sure
							the service asks for a password.
						</p>
					)}
				</>
			)}
		</Panel>
	);
}
