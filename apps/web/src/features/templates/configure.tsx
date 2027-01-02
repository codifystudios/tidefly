import { Globe } from "lucide-react";
import { Link } from "react-router";

import { NativeSelect } from "@/components/native-select.tsx";
import { Dot, Option } from "@/components/option.tsx";
import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import type { ServiceTemplate, TemplateField } from "@/lib/api/v1/types/index.ts";
import { useDashboard } from "@/providers/dashboard.ts";

import { PortInput } from "./port-input.tsx";

export type Choice = {
	version: string;
	projectId: string;
	expose: boolean;
	fields: Record<string, string>;
};

export const preset = ({ default: value }: TemplateField) =>
	typeof value === "string" || typeof value === "number" || typeof value === "boolean"
		? String(value)
		: "";

const routeKeys = ["domain", "port"];

// The fields that show: credentials are generated, some depend on another one.
export function shownFields(template: ServiceTemplate, { fields, expose }: Choice) {
	const own = (template.fields ?? []).filter((f) => f.type !== "credential");
	return {
		route: expose ? own.filter((f) => routeKeys.includes(f.key)) : [],
		other: own.filter(
			(f) => !routeKeys.includes(f.key) && (!f.depends_on || fields[f.depends_on] === "true")
		),
	};
}

export function complete(template: ServiceTemplate, choice: Choice, suggested: string) {
	const { route, other } = shownFields(template, choice);
	return (
		choice.projectId !== "" &&
		[...other, ...route.filter((f) => f.key !== "domain" || !suggested)].every(
			(f) => !f.required || (choice.fields[f.key] ?? "").trim() !== ""
		)
	);
}

type Props = {
	template: ServiceTemplate;
	choice: Choice;
	onChange: (choice: Choice) => void;
	suggested: string;
};

export function Configure({ template, choice, onChange, suggested }: Props) {
	const { projects, isAdmin } = useDashboard();
	const { route, other } = shownFields(template, choice);
	const set = (key: string, value: string) =>
		onChange({ ...choice, fields: { ...choice.fields, [key]: value } });
	const versions = template.versions ?? [];

	const text = (f: TemplateField, placeholder: string) => (
		<div key={f.key} className="space-y-1">
			<Label htmlFor={f.key}>
				{f.label}
				{f.required && !(f.key === "domain" && suggested) ? " *" : ""}
			</Label>
			<Input
				id={f.key}
				className="font-mono"
				placeholder={placeholder}
				value={choice.fields[f.key] ?? ""}
				onChange={(e) => set(f.key, e.target.value)}
			/>
			{f.hint && <p className="text-muted-foreground">{f.hint}</p>}
		</div>
	);

	return (
		<>
			{versions.length > 1 && (
				<Panel title="Version">
					<div className="flex flex-wrap gap-2">
						{versions.map((v) => (
							<Button
								key={v}
								variant={choice.version === v ? "default" : "outline"}
								aria-pressed={choice.version === v}
								onClick={() => onChange({ ...choice, version: v })}
							>
								{v}
							</Button>
						))}
					</div>
				</Panel>
			)}

			<Panel title="Service Configuration">
				<p className="font-medium">Project</p>
				{projects.length === 0 && (
					<p className="text-muted-foreground">
						{isAdmin ? (
							<Link to="/dashboard/projects/new" className="text-primary hover:underline">
								No projects yet. Create one first.
							</Link>
						) : (
							"You have no projects assigned. Contact an admin."
						)}
					</p>
				)}
				{projects.map((p) => (
					<Option
						key={p.id}
						selected={choice.projectId === p.id}
						icon={<Dot color={p.color} />}
						title={p.name}
						description={p.network_name}
						onClick={() => onChange({ ...choice, projectId: p.id })}
					/>
				))}

				{template.exposable && (
					<Option
						selected={choice.expose}
						icon={<Globe className="size-4" />}
						title="Expose via Traefik"
						description={
							template.protocol === "mysql"
								? "Reach it from outside over TLS, on a port of its own, shown on its page"
								: template.protocol === "tcp"
									? "Reach it from outside over TLS, on port 443"
									: "Create a public HTTPS route for this service"
						}
						onClick={() =>
							onChange({
								...choice,
								expose: !choice.expose,
								fields: choice.expose ? { ...choice.fields, domain: "" } : choice.fields,
							})
						}
					/>
				)}
				{route.map((f) =>
					f.type === "port" ? (
						<div key={f.key} className="space-y-1">
							<Label htmlFor={f.key}>{f.label}</Label>
							<PortInput
								id={f.key}
								value={choice.fields[f.key] ?? ""}
								onChange={(v) => set(f.key, v)}
							/>
						</div>
					) : (
						text(f, (f.key === "domain" && suggested) || f.placeholder || preset(f))
					)
				)}

				{other.map((f) =>
					f.type === "boolean" ? (
						<Option
							key={f.key}
							selected={choice.fields[f.key] === "true"}
							title={f.label}
							description={f.hint}
							onClick={() => set(f.key, choice.fields[f.key] === "true" ? "false" : "true")}
						/>
					) : f.type === "select" && f.options ? (
						<div key={f.key} className="space-y-1">
							<Label htmlFor={f.key}>{f.label}</Label>
							<NativeSelect
								id={f.key}
								className="w-full"
								value={choice.fields[f.key] ?? ""}
								onChange={(e) => set(f.key, e.target.value)}
							>
								{f.options.map((o) => (
									<option key={o.value} value={o.value}>
										{o.label}
									</option>
								))}
							</NativeSelect>
						</div>
					) : (
						text(f, f.placeholder ?? preset(f))
					)
				)}
			</Panel>
		</>
	);
}
