import { api } from "@/lib/api/typed.ts";

export const imagesApi = {
	list: (fetchFn?: typeof fetch) => api.get("/api/v1/images", { fetch: fetchFn }),
	containers: (id: string) => api.get("/api/v1/images/{id}/containers", { path: { id } }),
	delete: (id: string, force = false) =>
		api.delete("/api/v1/images/{id}", { path: { id }, query: { force } }),
};
