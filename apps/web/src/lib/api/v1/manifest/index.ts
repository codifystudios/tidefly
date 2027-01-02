import { api, type Schemas } from "@/lib/api/typed.ts";

export const servicesApi = {
	list: (fetchFn?: typeof fetch) => api.get("/api/v1/manifest", { fetch: fetchFn }),
	get: (id: string, fetchFn?: typeof fetch) =>
		api.get("/api/v1/manifest/{id}", { path: { id }, fetch: fetchFn }),
	create: (body: Schemas["DeployInput"]) => api.post("/api/v1/manifest", { body }),
	createFromTemplate: (body: Schemas["CreateFromTemplateInputBody"]) =>
		api.post("/api/v1/manifest/from-template", { body }),
	update: (id: string, body: Schemas["ServiceUpdateInputBody"]) =>
		api.patch("/api/v1/manifest/{id}", { path: { id }, body }),
	setExpose: (id: string, body: Schemas["ExposeChange"]) =>
		api.put("/api/v1/manifest/{id}/expose", { path: { id }, body }),
	delete: (id: string) => api.delete("/api/v1/manifest/{id}", { path: { id } }),
	redeploy: (id: string, image?: string) =>
		api.post("/api/v1/manifest/{id}/redeploy", { path: { id }, body: { image } }),
};
