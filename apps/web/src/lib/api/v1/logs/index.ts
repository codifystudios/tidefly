import type { paths } from "@/lib/api/schema.d.ts";
import { api } from "@/lib/api/typed.ts";

type AppParams = paths["/api/v1/logs/app"]["get"]["parameters"]["query"];
type AuditParams = paths["/api/v1/logs/audit"]["get"]["parameters"]["query"];

export const logsApi = {
	listApp: (query: AppParams = {}) => api.get("/api/v1/logs/app", { query }),
	listAudit: (query: AuditParams = {}) => api.get("/api/v1/logs/audit", { query }),
};
