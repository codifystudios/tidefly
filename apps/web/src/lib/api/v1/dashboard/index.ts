import { api } from "@/lib/api/typed.ts";

export const dashboardApi = {
	overview: () => api.get("/api/v1/dashboard/overview"),
};
