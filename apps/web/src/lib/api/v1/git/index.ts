import { api, type Schemas } from "@/lib/api/typed.ts";

export const gitApi = {
	// Integrations
	list: (fetchFn?: typeof fetch) => api.get("/api/v1/git/integrations", { fetch: fetchFn }),
	get: (id: string, fetchFn?: typeof fetch) =>
		api.get("/api/v1/git/integrations/{id}", { path: { id }, fetch: fetchFn }),
	create: (body: Schemas["GitCreateInputBody"]) => api.post("/api/v1/git/integrations", { body }),
	delete: (id: string) => api.delete("/api/v1/git/integrations/{id}", { path: { id } }),
	validate: (id: string) => api.post("/api/v1/git/integrations/{id}/validate", { path: { id } }),
	setShares: (id: string, projectIds: string[]) =>
		api.put("/api/v1/git/integrations/{id}/shares", {
			path: { id },
			body: { project_ids: projectIds },
		}),

	// Repositories & Branches
	listRepositories: (id: string) =>
		api.get("/api/v1/git/integrations/{id}/repositories", { path: { id } }),
	listBranches: (id: string, owner: string, repo: string) =>
		api.get("/api/v1/git/integrations/{id}/repositories/{owner}/{repo}/branches", {
			path: { id, owner, repo },
		}),
};
