import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link } from "react-router";
import { toast } from "sonner";

import { CopyField } from "@/components/copy-field.tsx";
import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { servicesApi } from "@/lib/api/v1/manifest/index.ts";
import { systemApi } from "@/lib/api/v1/system/index.ts";
import { templatesApi } from "@/lib/api/v1/templates/index.ts";
import type { ServiceTemplate } from "@/lib/api/v1/types/index.ts";
import { useDashboard } from "@/providers/dashboard.ts";

import { complete, Configure, preset, type Choice } from "./configure.tsx";
import { Picker } from "./picker.tsx";

export function TemplateWizard() {
	const { projects } = useDashboard();
	const queries = useQueryClient();
	const summaries = useQuery({ queryKey: ["templates"], queryFn: () => templatesApi.list() });
	const system = useQuery({ queryKey: ["system-info"], queryFn: () => systemApi.info() });
	const [template, setTemplate] = useState<ServiceTemplate | null>(null);
	const [choice, setChoice] = useState<Choice>({
		version: "",
		projectId: "",
		expose: false,
		fields: {},
	});

	const load = useMutation({
		mutationFn: (slug: string) => templatesApi.get(slug),
		onSuccess: (next) => {
			setTemplate(next);
			setChoice({
				version: next.default_version ?? next.versions?.[0] ?? "latest",
				projectId: projects.length === 1 ? projects[0].id : "",
				expose: false,
				fields: Object.fromEntries(
					(next.fields ?? []).filter((f) => f.type !== "credential").map((f) => [f.key, preset(f)])
				),
			});
		},
		onError: (error) => toast.error(error.message),
	});

	// The name the service gets if none is entered.
	const name = choice.fields.service_name?.trim().toLowerCase();
	const suggested = system.data?.base_domain && name ? `${name}.${system.data.base_domain}` : "";

	// The result stays until it is left: the credentials are shown only once.
	const deploy = useMutation({
		mutationFn: (t: ServiceTemplate) =>
			servicesApi.createFromTemplate({
				slug: t.slug,
				version: choice.version,
				fields: choice.fields,
				project_id: choice.projectId,
				expose: choice.expose,
			}),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["dashboard"] }),
	});

	function reset() {
		deploy.reset();
		setTemplate(null);
	}

	if (!template) {
		return (
			<div className="space-y-4">
				<h1 className="text-lg font-semibold">Deploy a Service</h1>
				{summaries.error && <p className="text-destructive">{summaries.error.message}</p>}
				<Picker
					summaries={summaries.data ?? []}
					disabled={load.isPending}
					onSelect={(slug) => load.mutate(slug)}
				/>
			</div>
		);
	}

	if (deploy.isSuccess) {
		const host = choice.fields.domain?.trim() || suggested;
		// A database gets its port only after this.
		const address =
			choice.expose && host && template.protocol !== "mysql"
				? template.protocol === "tcp"
					? `${host}:443`
					: `https://${host}`
				: null;
		const credentials = Object.entries(deploy.data.credentials ?? {});
		return (
			<div className="mx-auto max-w-2xl space-y-4">
				<h1 className="text-lg font-semibold">Service Deployed</h1>
				<p className="text-muted-foreground">{template.name} is now running.</p>
				{address && (
					<CopyField
						label={template.protocol === "tcp" ? "Address (connect with TLS)" : "Public URL"}
						value={address}
					/>
				)}
				{credentials.length > 0 && (
					<Panel title="Generated Credentials">
						<p className="text-warning">Save these now — they won't be shown again.</p>
						{credentials.map(([key, value]) => (
							<CopyField
								key={key}
								label={template.fields?.find((f) => f.key === key)?.label ?? key}
								value={value}
							/>
						))}
					</Panel>
				)}
				<div className="flex justify-end gap-2">
					<Button
						variant="outline"
						nativeButton={false}
						render={<Link to="/dashboard/containers" />}
					>
						View Services
					</Button>
					<Button onClick={reset}>Deploy Another</Button>
				</div>
			</div>
		);
	}

	return (
		<div className="mx-auto max-w-2xl space-y-4">
			<h1 className="text-lg font-semibold">Configure {template.name}</h1>
			<Configure template={template} choice={choice} onChange={setChoice} suggested={suggested} />
			{deploy.error && (
				<p role="alert" className="text-destructive">
					{deploy.error.message}
				</p>
			)}
			<div className="flex justify-end gap-2">
				<Button variant="outline" disabled={deploy.isPending} onClick={reset}>
					Back
				</Button>
				<Button
					disabled={!complete(template, choice, suggested) || deploy.isPending}
					onClick={() => deploy.mutate(template)}
				>
					{deploy.isPending ? "Deploying…" : `Deploy ${template.name}`}
				</Button>
			</div>
		</div>
	);
}
