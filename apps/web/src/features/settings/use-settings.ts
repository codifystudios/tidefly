import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";

import { adminApi } from "@/lib/api/v1/admin/index.ts";

type Patch = Parameters<typeof adminApi.updateSettings>[0];

export type Settings = Awaited<ReturnType<typeof adminApi.getSettings>>;

export function useSettings() {
	return useQuery({ queryKey: ["admin-settings"], queryFn: () => adminApi.getSettings() });
}

export function useSaveSettings() {
	const queries = useQueryClient();
	return useMutation({
		mutationFn: (patch: Patch) => adminApi.updateSettings(patch),
		onSuccess: async () => {
			await queries.invalidateQueries({ queryKey: ["admin-settings"] });
			toast.success("Settings saved");
		},
		onError: (error) => toast.error(error.message),
	});
}
