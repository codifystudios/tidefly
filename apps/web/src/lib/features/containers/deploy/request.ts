// What the deploy wizard sends, apart from its markup.
import type { ServiceCreateRequest } from "#lib/api/v1/types/manifest.ts";

import { envComplete, envVars, type Row } from "../EnvEditor.svelte";

export type SourceType = "image" | "git" | "dockerfile" | "compose";

export type DeployForm = {
	source: SourceType;
	image: string;
	repoUrl: string;
	branch: string;
	gitIntegrationId: string | null;
	dockerfile: string;
	compose: string;
	projectId: string;
	serviceName: string;
	expose: boolean;
	port: string;
	domain: string;
	protocol: "http" | "tcp";
	env: Row[];
};

export function imageName(image: string): string {
	const base = image.trim().split("/").pop()?.split(/[:@]/)[0] ?? "";
	return base.toLowerCase().replace(/[^a-z0-9-]/g, "-");
}

// A Compose file names its own routes and variables.
export function configValid(form: DeployForm, baseDomain?: string): boolean {
	const own = form.source !== "compose";
	if (!form.projectId || !form.serviceName.trim()) return false;
	if (form.expose) {
		if (!(parseInt(form.port, 10) > 0)) return false;
		// A TCP service is found by its name, so it needs one.
		if (own && form.protocol === "tcp" && !form.domain.trim() && !baseDomain) return false;
	}
	return !own || envComplete(form.env);
}

export function deployRequest(form: DeployForm): ServiceCreateRequest {
	const request: ServiceCreateRequest = {
		name: form.serviceName.trim(),
		project_id: form.projectId,
		expose: form.expose,
		port: form.expose && form.port ? parseInt(form.port, 10) : undefined,
		domain: form.domain.trim() || undefined,
		protocol: form.expose && form.source !== "compose" ? form.protocol : undefined,
	};

	switch (form.source) {
		case "image":
			request.image = form.image.trim();
			break;
		case "git":
			request.git_url = form.repoUrl;
			request.branch = form.branch;
			request.git_integration_id = form.gitIntegrationId ?? undefined;
			break;
		case "dockerfile":
			request.dockerfile = form.dockerfile.trim();
			break;
		case "compose":
			request.compose = form.compose.trim();
			request.stack_name = form.serviceName.trim();
			break;
	}

	if (form.source !== "compose" && form.env.length > 0) request.env = envVars(form.env);
	return request;
}
