import { tokenStore } from "@/lib/api/client.ts";
import { api, type Schemas } from "@/lib/api/typed.ts";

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
		api.get("/api/v1/containers", { query: { all }, fetch: fetchFn }),
	get: (id: string, worker?: string, fetchFn?: typeof fetch) =>
		api.get("/api/v1/containers/{id}", { path: { id }, query: { worker }, fetch: fetchFn }),
	start: (id: string, worker?: string) =>
		api.post("/api/v1/containers/{id}/start", { path: { id }, query: { worker } }),
	stop: (id: string, worker?: string) =>
		api.post("/api/v1/containers/{id}/stop", { path: { id }, query: { worker } }),
	restart: (id: string, worker?: string) =>
		api.post("/api/v1/containers/{id}/restart", { path: { id }, query: { worker } }),
	// ── Resources ─────────────────────────────────────────────────────────────
	getResources: (id: string, worker?: string) =>
		api.get("/api/v1/containers/{id}/resources", { path: { id }, query: { worker } }),
	updateResources: (id: string, body: Schemas["UpdateResourcesInputBody"], worker?: string) =>
		api.patch("/api/v1/containers/{id}/resources", { path: { id }, query: { worker }, body }),
	// ── Streaming ─────────────────────────────────────────────────────────────
	// These routes are not part of the OpenAPI document.
	logsUrl: (id: string, worker?: string) => withToken(on(`/api/v1/containers/${id}/logs`, worker)),
	statsUrl: (id: string, worker?: string) =>
		withToken(on(`/api/v1/containers/${id}/stats`, worker)),
	execUrl: (id: string, worker?: string) => withToken(on(`/api/v1/containers/${id}/exec`, worker)),
};
