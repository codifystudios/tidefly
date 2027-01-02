import {
	adminDomainCheck,
	adminSettingsGet,
	adminSettingsTest,
	adminSettingsUpdate,
	adminUsersCreate,
	adminUsersDelete,
	adminUsersList,
	adminUsersProjects,
	adminUsersResetPw,
	adminUsersUpdate,
} from "@/lib/api/generated/sdk.gen.ts";
import type * as gen from "@/lib/api/generated/types.gen.ts";

export const adminApi = {
	// ── Users ──────────────────────────────────────────────────────────────
	listUsers: () => adminUsersList(),
	createUser: (body: gen.CreateUserInputBody) => adminUsersCreate({ body }),
	updateUser: (id: string, body: gen.UpdateUserInputBody) =>
		adminUsersUpdate({ path: { id }, body }),
	resetUserPassword: (id: string) => adminUsersResetPw({ path: { id } }),
	deleteUser: (id: string) => adminUsersDelete({ path: { id } }),
	setUserProjects: (id: string, projectIds: string[]) =>
		adminUsersProjects({
			path: { id },
			body: { project_ids: projectIds },
		}),

	checkDomain: (domain: string) => adminDomainCheck({ body: { domain } }),

	// ── Settings ───────────────────────────────────────────────────────────
	getSettings: () => adminSettingsGet(),
	updateSettings: (body: gen.UpdateSettingsInputBody) => adminSettingsUpdate({ body }),
	testNotification: (channel: string) => adminSettingsTest({ path: { channel } }),
};
