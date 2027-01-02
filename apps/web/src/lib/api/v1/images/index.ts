import { imagesContainers, imagesDelete, imagesList } from "@/lib/api/generated/sdk.gen.ts";

export const imagesApi = {
	list: () => imagesList(),
	containers: (id: string) => imagesContainers({ path: { id } }),
	delete: (id: string, force = false) => imagesDelete({ path: { id }, query: { force } }),
};
