import { api, type Schemas } from "@/lib/api/typed.ts";

const base = "/api/v1/projects/{pid}/webhooks";

export const webhooksApi = {
	list: (pid: string, fetchFn?: typeof fetch) => api.get(base, { path: { pid }, fetch: fetchFn }),
	get: (pid: string, id: string, fetchFn?: typeof fetch) =>
		api.get(`${base}/{id}`, { path: { pid, id }, fetch: fetchFn }),
	create: (pid: string, body: Schemas["WebhookCreateInputBody"]) =>
		api.post(base, { path: { pid }, body }),
	update: (pid: string, id: string, body: Schemas["WebhookUpdateInputBody"]) =>
		api.patch(`${base}/{id}`, { path: { pid, id }, body }),
	delete: (pid: string, id: string) => api.delete(`${base}/{id}`, { path: { pid, id } }),
	rotate: (pid: string, id: string) => api.post(`${base}/{id}/rotate`, { path: { pid, id } }),
	deliveries: (pid: string, id: string, fetchFn?: typeof fetch) =>
		api.get(`${base}/{id}/deliveries`, { path: { pid, id }, fetch: fetchFn }),
};
