import { api, type Schemas } from "@/lib/api/typed.ts";

export const backupApi = {
	getConfig: () => api.get("/api/v1/backups/config"),
	saveConfig: (body: Schemas["SaveConfigInputBody"]) => api.put("/api/v1/backups/config", { body }),
	testConnection: () => api.post("/api/v1/backups/config/test"),
	createPostgresBackup: (body: Schemas["BackupPostgresInputBody"]) =>
		api.post("/api/v1/backups/postgres", { body }),
	listBackups: (projectId?: string, serviceId?: string) =>
		api.get("/api/v1/backups", { query: { project_id: projectId, service_id: serviceId } }),
	getDownloadUrl: (id: number) =>
		api.get("/api/v1/backups/{id}/download", { path: { id: String(id) } }),
	restore: (id: number, body: Schemas["RestoreInputBody"]) =>
		api.post("/api/v1/backups/{id}/restore", { path: { id: String(id) }, body }),
};
