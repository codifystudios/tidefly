import { api } from "@/lib/api/typed.ts";

export const templatesApi = {
	list: (fetchFn?: typeof fetch) => api.get("/api/v1/templates", { fetch: fetchFn }),
	get: (slug: string, fetchFn?: typeof fetch) =>
		api.get("/api/v1/templates/{slug}", { path: { slug }, fetch: fetchFn }),
};
