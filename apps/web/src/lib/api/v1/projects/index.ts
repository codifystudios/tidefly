import { api } from "#lib/api/index.ts";
import type { Container } from "#lib/api/v1/types/containers.js";
import type {
	CreateProjectRequest,
	Project,
	UpdateProjectRequest,
} from "#lib/api/v1/types/projects.js";

export interface Secret {
	name: string;
	version: number;
	updated_at: string;
	// Outdated services still run with an older value.
	services: { id: string; name: string; outdated: boolean }[];
}

export const projectsApi = {
	listSecrets: (id: string) => api.get<Secret[]>(`/api/v1/projects/${id}/secrets`),
	setSecret: (id: string, name: string, value: string) =>
		api.put<{ version: number }>(`/api/v1/projects/${id}/secrets/${encodeURIComponent(name)}`, {
			value,
		}),
	deleteSecret: (id: string, name: string) =>
		api.delete<void>(`/api/v1/projects/${id}/secrets/${encodeURIComponent(name)}`),
	list: (fetchFn?: typeof fetch) => api.get<Project[]>("/api/v1/projects", fetchFn),
	get: (id: string, fetchFn?: typeof fetch) => api.get<Project>(`/api/v1/projects/${id}`, fetchFn),
	create: (body: CreateProjectRequest) => api.post<Project>("/api/v1/projects", body),
	update: (id: string, body: UpdateProjectRequest) =>
		api.put<Project>(`/api/v1/projects/${id}`, body),
	delete: (id: string) => api.delete<void>(`/api/v1/projects/${id}`),
	listContainers: (id: string, fetchFn?: typeof fetch) =>
		api.get<Container[]>(`/api/v1/projects/${id}/containers`, fetchFn),
};
