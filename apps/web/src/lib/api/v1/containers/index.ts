import { tokenStore } from "@/lib/api/client.ts";
import {
	containersGet,
	containersGetResources,
	containersList,
	containersRestart,
	containersStart,
	containersStop,
	containersUpdateResources,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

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
	list: (all = false) => containersList({ query: { all } }),
	get: (id: string, worker?: string) => containersGet({ path: { id }, query: { worker } }),
	start: (id: string, worker?: string) => containersStart({ path: { id }, query: { worker } }),
	stop: (id: string, worker?: string) => containersStop({ path: { id }, query: { worker } }),
	restart: (id: string, worker?: string) => containersRestart({ path: { id }, query: { worker } }),
	// ── Resources ─────────────────────────────────────────────────────────────
	getResources: (id: string, worker?: string) =>
		containersGetResources({ path: { id }, query: { worker } }),
	updateResources: (id: string, body: gen.UpdateResourcesInputBody, worker?: string) =>
		containersUpdateResources({ path: { id }, query: { worker }, body }),
	// ── Streaming ─────────────────────────────────────────────────────────────
	// These routes are not part of the OpenAPI document.
	logsUrl: (id: string, worker?: string) => withToken(on(`/api/v1/containers/${id}/logs`, worker)),
	statsUrl: (id: string, worker?: string) =>
		withToken(on(`/api/v1/containers/${id}/stats`, worker)),
	execUrl: (id: string, worker?: string) => withToken(on(`/api/v1/containers/${id}/exec`, worker)),
};
