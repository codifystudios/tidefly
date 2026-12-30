import { api } from "#lib/api/index.ts";
import type { DashboardOverview } from "#lib/api/v1/types/index.ts";

export const dashboardApi = {
	overview: (): Promise<DashboardOverview> =>
		api.get<DashboardOverview>("/api/v1/dashboard/overview"),
};
