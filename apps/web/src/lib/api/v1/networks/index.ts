import { api } from "@/lib/api/typed.ts";

export const networksApi = {
	list: (fetchFn?: typeof fetch) => api.get("/api/v1/networks", { fetch: fetchFn }),
	get: (id: string, fetchFn?: typeof fetch) =>
		api.get("/api/v1/networks/{id}", { path: { id }, fetch: fetchFn }),
	containers: (id: string) => api.get("/api/v1/networks/{id}/containers", { path: { id } }),
	delete: (id: string) => api.delete("/api/v1/networks/{id}", { path: { id } }),
};
