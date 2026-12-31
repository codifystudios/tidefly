import { tokenStore } from "#lib/api/client.ts";
import { api } from "#lib/api/index.ts";
import type {
	Container,
	ContainerDetails,
	ContainerStatus,
	ResourceLimits,
} from "#lib/api/v1/types/containers.js";

// A container of a worker is addressed with the ID of the worker.
function on(path: string, worker?: string): string {
	return worker ? `${path}?worker=${encodeURIComponent(worker)}` : path;
}

export function containerHref(c: { id: string; worker_id?: string }): string {
	return on(`/dashboard/containers/${c.id}`, c.worker_id);
}

function withToken(url: string): string {
	const token = tokenStore.get();
	if (!token) return url;
	return `${url}${url.includes("?") ? "&" : "?"}token=${encodeURIComponent(token)}`;
}

export const containersApi = {
	// ── CRUD ──────────────────────────────────────────────────────────────────
	list: (all = false, fetchFn?: typeof fetch) =>
		api.get<Container[]>(`/api/v1/containers?all=${all}`, fetchFn),
	get: (id: string, worker?: string, fetchFn?: typeof fetch) =>
		api.get<ContainerDetails>(on(`/api/v1/containers/${id}`, worker), fetchFn),
	start: (id: string, worker?: string) =>
		api.post<{ status: ContainerStatus }>(on(`/api/v1/containers/${id}/start`, worker)),
	stop: (id: string, worker?: string) =>
		api.post<{ status: ContainerStatus }>(on(`/api/v1/containers/${id}/stop`, worker)),
	restart: (id: string, worker?: string) =>
		api.post<{ status: ContainerStatus }>(on(`/api/v1/containers/${id}/restart`, worker)),
	// ── Resources ─────────────────────────────────────────────────────────────
	getResources: (id: string, worker?: string) =>
		api.get<ResourceLimits>(on(`/api/v1/containers/${id}/resources`, worker)),
	updateResources: (id: string, body: ResourceLimits, worker?: string) =>
		api.patch<{ message: string; restart_required: boolean; applied: string[] }>(
			on(`/api/v1/containers/${id}/resources`, worker),
			body
		),
	// ── Streaming ─────────────────────────────────────────────────────────────
	logsUrl: (id: string, worker?: string) => withToken(on(`/api/v1/containers/${id}/logs`, worker)),
	statsUrl: (id: string, worker?: string) =>
		withToken(on(`/api/v1/containers/${id}/stats`, worker)),
	execUrl: (id: string, worker?: string) => withToken(on(`/api/v1/containers/${id}/exec`, worker)),
};
