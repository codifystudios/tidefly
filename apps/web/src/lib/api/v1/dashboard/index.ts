import { dashboardOverview } from "@/lib/api/generated/sdk.gen.ts";

export const dashboardApi = {
	overview: () => dashboardOverview(),
};
