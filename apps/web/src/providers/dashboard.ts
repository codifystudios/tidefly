import { createContext, useContext } from "react";

import type { DashboardOverview } from "@/lib/api/v1/types/dashboard.ts";
import type { User } from "@/lib/api/v1/types/index.ts";

export type Dashboard = {
	data: DashboardOverview;
	user: User;
	isAdmin: boolean;
	// Members see the projects they were added to.
	projects: NonNullable<DashboardOverview["projects"]>;
};

export const DashboardContext = createContext<Dashboard | null>(null);

export function useDashboard(): Dashboard {
	const dashboard = useContext(DashboardContext);
	if (!dashboard) throw new Error("outside of the dashboard layout");
	return dashboard;
}
