import { volumesContainers, volumesDelete, volumesList } from "@/lib/api/generated/sdk.gen.ts";

export const volumesApi = {
	list: () => volumesList(),
	containers: (id: string) => volumesContainers({ path: { id } }),
	delete: (id: string) => volumesDelete({ path: { id } }),
};
