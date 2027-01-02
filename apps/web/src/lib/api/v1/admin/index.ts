import { api, type Schemas } from "@/lib/api/typed.ts";

export const adminApi = {
	// ── Users ──────────────────────────────────────────────────────────────
	listUsers: () => api.get("/api/v1/admin/users"),
	createUser: (body: Schemas["CreateUserInputBody"]) => api.post("/api/v1/admin/users", { body }),
	updateUser: (id: string, body: Schemas["UpdateUserInputBody"]) =>
		api.patch("/api/v1/admin/users/{id}", { path: { id }, body }),
	resetUserPassword: (id: string) =>
		api.post("/api/v1/admin/users/{id}/reset-password", { path: { id } }),
	deleteUser: (id: string) => api.delete("/api/v1/admin/users/{id}", { path: { id } }),
	setUserProjects: (id: string, projectIds: string[]) =>
		api.put("/api/v1/admin/users/{id}/projects", {
			path: { id },
			body: { project_ids: projectIds },
		}),

	checkDomain: (domain: string) => api.post("/api/v1/admin/domain-check", { body: { domain } }),

	// ── Settings ───────────────────────────────────────────────────────────
	getSettings: () => api.get("/api/v1/admin/settings"),
	updateSettings: (body: Schemas["UpdateSettingsInputBody"]) =>
		api.patch("/api/v1/admin/settings", { body }),
	testNotification: (channel: string) =>
		api.post("/api/v1/admin/settings/test/{channel}", { path: { channel } }),
};
