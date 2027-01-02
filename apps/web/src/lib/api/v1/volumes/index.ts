import { api } from "@/lib/api/typed.ts";

export const volumesApi = {
	list: (fetchFn?: typeof fetch) => api.get("/api/v1/volumes", { fetch: fetchFn }),
	containers: (id: string) => api.get("/api/v1/volumes/{id}/containers", { path: { id } }),
	delete: (id: string) => api.delete("/api/v1/volumes/{id}", { path: { id } }),
};
