import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Box, ChevronLeft, FileCode, GitBranch, Layers, Rocket } from "lucide-react";
import { useState } from "react";
import { Link } from "react-router";

import { Option } from "@/components/option.tsx";
import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { LimitsNotice } from "@/components/warning.tsx";
import { EnvEditor } from "@/features/containers/env-editor.tsx";
import { agentApi } from "@/lib/api/v1/agent/index.ts";
import { servicesApi } from "@/lib/api/v1/manifest/index.ts";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";
import { systemApi } from "@/lib/api/v1/system/index.ts";
import {
	configValid,
	deployRequest,
	imageName,
	type DeployForm,
	type SourceType,
} from "@/lib/features/containers/deploy/request.ts";

import { ConfigStep } from "./config-step.tsx";
import { GitStep, type Repo } from "./git-step.tsx";

const sources = [
	{ type: "image", label: "Container Image", desc: "Any public or private OCI image", icon: Box },
	{
		type: "git",
		label: "Git Repository",
		desc: "GitHub, GitLab, Gitea or Bitbucket",
		icon: GitBranch,
	},
	{ type: "dockerfile", label: "Dockerfile", desc: "Build from a Dockerfile", icon: FileCode },
	{ type: "compose", label: "Docker Compose", desc: "A stack of several services", icon: Layers },
] as const;

const empty: DeployForm = {
	source: "image",
	image: "",
	repoUrl: "",
	branch: "",
	gitIntegrationId: null,
	dockerfile:
		"FROM nginx:alpine\nRUN echo '<h1>Hello from Tidefly!</h1>' > /usr/share/nginx/html/index.html\nEXPOSE 80",
	compose:
		'services:\n  app:\n    image: nginx:alpine\n    ports:\n      - "8080:80"\n    restart: unless-stopped',
	projectId: "",
	serviceName: "",
	expose: false,
	port: "",
	domain: "",
	protocol: "http",
	env: [],
};

function Code({
	label,
	value,
	onChange,
}: {
	label: string;
	value: string;
	onChange: (v: string) => void;
}) {
	return (
		<textarea
			aria-label={label}
			rows={16}
			spellCheck={false}
			className="border-input bg-background focus-visible:ring-ring w-full resize-none rounded-md border px-3 py-2 font-mono outline-none focus-visible:ring-1"
			value={value}
			onChange={(e) => onChange(e.target.value)}
		/>
	);
}

export function DeployWizard() {
	const queries = useQueryClient();
	const [step, setStep] = useState<1 | 2 | 3 | 4>(1);
	const [form, setForm] = useState(empty);
	const [repo, setRepo] = useState<Repo | null>(null);
	const [deploying, setDeploying] = useState(false);
	const [error, setError] = useState<string | null>(null);

	const workers = useQuery({
		queryKey: ["workers"],
		queryFn: () => agentApi.listWorkers(),
		staleTime: 30_000,
	});
	const projects = useQuery({ queryKey: ["projects", "list"], queryFn: () => projectsApi.list() });
	const system = useQuery({ queryKey: ["system-info"], queryFn: () => systemApi.info() });

	const set = (next: Partial<DeployForm>) =>
		setForm((old) => {
			const changed = { ...old, ...next };
			// A secret of another project is of no use in this one.
			if (old.projectId && changed.projectId !== old.projectId) {
				changed.env = changed.env.map((r) => (r.secret ? { ...r, text: "" } : r));
			}
			return changed;
		});

	// The project decides the server, the first deploy into it chooses one.
	const node = projects.data?.find((p) => p.id === form.projectId)?.worker_id;
	const target = node ? workers.data?.find((w) => w.id === node) : undefined;
	const missing = node ? target?.missing_limits : system.data?.missing_limits;
	const server = node ? (target?.name ?? "a worker") : "The Plane";

	async function deploy() {
		setDeploying(true);
		setError(null);
		try {
			await servicesApi.create(deployRequest(form));
			setStep(4);
			void queries.invalidateQueries({ queryKey: ["dashboard"] });
		} catch (e) {
			setError(e instanceof Error ? e.message : String(e));
		} finally {
			setDeploying(false);
		}
	}

	function reset() {
		setForm(empty);
		setRepo(null);
		setError(null);
		setStep(1);
	}

	const back = (to: 1 | 2) => (
		<Button variant="outline" onClick={() => setStep(to)}>
			<ChevronLeft /> Back
		</Button>
	);

	const ready: Record<SourceType, boolean> = {
		image: !!form.image.trim(),
		git: !!repo && !!form.branch,
		dockerfile: !!form.dockerfile.trim(),
		compose: !!form.compose.trim(),
	};

	return (
		<div className="mx-auto max-w-2xl space-y-4">
			<h1 className="text-lg font-semibold">Deploy a Service</h1>

			{step === 1 &&
				sources.map((s) => (
					<Option
						key={s.type}
						icon={<s.icon className="text-primary size-5" />}
						title={s.label}
						description={s.desc}
						onClick={() => {
							set({ source: s.type });
							setStep(2);
						}}
					/>
				))}

			{step === 2 && (
				<>
					{form.source === "image" && (
						<Panel title="Container Image">
							<Label htmlFor="image">Image</Label>
							<Input
								id="image"
								className="font-mono"
								placeholder="nginx:alpine or ghcr.io/myorg/myapp:latest"
								value={form.image}
								onChange={(e) => set({ image: e.target.value })}
							/>
							<p className="text-muted-foreground">Docker Hub, GHCR, ECR — any registry works</p>
						</Panel>
					)}
					{form.source === "git" && (
						<GitStep
							integrationId={form.gitIntegrationId}
							repo={repo}
							branch={form.branch}
							onIntegration={(gitIntegrationId) => {
								setRepo(null);
								set({ gitIntegrationId, branch: "", serviceName: "" });
							}}
							onRepo={(next) => {
								setRepo(next);
								set({
									repoUrl: next?.cloneUrl ?? "",
									branch: "",
									serviceName:
										form.serviceName ||
										(next?.name.toLowerCase().replace(/[^a-z0-9-]/g, "-") ?? ""),
								});
							}}
							onBranch={(branch) => set({ branch })}
						/>
					)}
					{form.source === "dockerfile" && (
						<Panel title="Dockerfile">
							<Code
								label="Dockerfile"
								value={form.dockerfile}
								onChange={(dockerfile) => set({ dockerfile })}
							/>
						</Panel>
					)}
					{form.source === "compose" && (
						<Panel title="docker-compose.yml">
							<p className="text-muted-foreground">
								Each service becomes a Tidefly service. Project secrets go into a service as{" "}
								<code>x-tidefly-secrets</code>.
							</p>
							<Code
								label="Compose file"
								value={form.compose}
								onChange={(compose) => set({ compose })}
							/>
						</Panel>
					)}
					<div className="flex justify-between">
						{back(1)}
						<Button
							disabled={!ready[form.source]}
							onClick={() => {
								// The name is filled in once the image is complete, not while it is typed.
								if (form.source === "image" && !form.serviceName) {
									set({ serviceName: imageName(form.image) });
								}
								setStep(3);
							}}
						>
							Continue
						</Button>
					</div>
				</>
			)}

			{step === 3 && (
				<>
					<ConfigStep form={form} onChange={set} />
					{form.source !== "compose" && (
						<Panel title="Variables">
							<p className="text-muted-foreground">
								Environment of the container, as values or secrets of the project.
							</p>
							<EnvEditor
								rows={form.env}
								onChange={(env) => set({ env })}
								projectId={form.projectId}
							/>
						</Panel>
					)}
					{form.projectId && (
						<>
							{node === null && (
								<p className="text-muted-foreground">
									The first deploy chooses the server of this project.
								</p>
							)}
							{node && <p className="text-muted-foreground">This project runs on {server}.</p>}
							<LimitsNotice missing={missing} subject={server} />
						</>
					)}
					<div className="flex justify-between">
						{back(2)}
						<Button
							disabled={!configValid(form, system.data?.base_domain) || deploying}
							onClick={() => void deploy()}
						>
							<Rocket /> {deploying ? "Deploying…" : "Deploy"}
						</Button>
					</div>
					{error && (
						<p role="alert" className="text-destructive">
							{error}
						</p>
					)}
				</>
			)}

			{step === 4 && (
				<Panel title="Service deployed">
					<p>
						<strong>{form.serviceName}</strong> is being started. It will be ready in a moment.
					</p>
					<div className="flex gap-2">
						<Button variant="outline" onClick={reset}>
							Deploy another
						</Button>
						<Button nativeButton={false} render={<Link to="/dashboard/containers" />}>
							View services
						</Button>
					</div>
				</Panel>
			)}
		</div>
	);
}
