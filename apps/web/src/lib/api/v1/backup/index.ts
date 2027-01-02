import {
	backupDownloadUrl,
	backupGetConfig,
	backupList,
	backupPostgresCreate,
	backupPostgresRestore,
	backupSaveConfig,
	backupTestConnection,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

export const backupApi = {
	getConfig: () => backupGetConfig(),
	saveConfig: (body: gen.SaveConfigInputBody) => backupSaveConfig({ body }),
	testConnection: () => backupTestConnection(),
	createPostgresBackup: (body: gen.BackupPostgresInputBody) => backupPostgresCreate({ body }),
	listBackups: (projectId?: string, serviceId?: string) =>
		backupList({ query: { project_id: projectId, service_id: serviceId } }),
	getDownloadUrl: (id: number) => backupDownloadUrl({ path: { id: String(id) } }),
	restore: (id: number, body: gen.RestoreInputBody) =>
		backupPostgresRestore({ path: { id: String(id) }, body }),
};
