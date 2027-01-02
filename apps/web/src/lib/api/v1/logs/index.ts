import { logsApp, logsAudit } from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

type AppParams = gen.LogsAppData["query"];
type AuditParams = gen.LogsAuditData["query"];

export const logsApi = {
	listApp: (query: AppParams = {}) => logsApp({ query }),
	listAudit: (query: AuditParams = {}) => logsAudit({ query }),
};
