import {
	systemHealth,
	systemInfo,
	systemPorts,
	systemUpdate,
	systemVersion,
} from "@/lib/api/generated/sdk.gen.ts";

export const systemApi = {
	health: () => systemHealth(),
	info: () => systemInfo(),
	usedPorts: () => systemPorts(),
	version: () => systemVersion(),
	triggerUpdate: () => systemUpdate(),
};
