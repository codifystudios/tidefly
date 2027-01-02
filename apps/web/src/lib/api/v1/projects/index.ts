import { api, type Schemas } from "@/lib/api/typed.ts";

export type Secret = Schemas["SecretInfo"];

export const projectsApi = {
	listSecrets: (id: string) => api.get("/api/v1/projects/{id}/secrets", { path: { id } }),
	setSecret: (id: string, name: string, value: string) =>
		api.put("/api/v1/projects/{id}/secrets/{name}", { path: { id, name }, body: { value } }),
	deleteSecret: (id: string, name: string) =>
		api.delete("/api/v1/projects/{id}/secrets/{name}", { path: { id, name } }),
	list: (fetchFn?: typeof fetch) => api.get("/api/v1/projects", { fetch: fetchFn }),
	get: (id: string, fetchFn?: typeof fetch) =>
		api.get("/api/v1/projects/{id}", { path: { id }, fetch: fetchFn }),
	create: (body: Schemas["CreateBody"]) => api.post("/api/v1/projects", { body }),
	update: (id: string, body: Schemas["UpdateBody"]) =>
		api.put("/api/v1/projects/{id}", { path: { id }, body }),
	delete: (id: string) => api.delete("/api/v1/projects/{id}", { path: { id } }),
	listContainers: (id: string, fetchFn?: typeof fetch) =>
		api.get("/api/v1/projects/{id}/containers", { path: { id }, fetch: fetchFn }),
};
