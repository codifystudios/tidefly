import {
	notifAck,
	notifCount,
	notifDelete,
	notifDeleteAcked,
	notifList,
	notifListAll,
} from "@/lib/api/generated/sdk.gen.ts";

const acknowledge = (id: string) => notifAck({ path: { id } });

export const notificationsApi = {
	list: () => notifList(),
	listAll: () => notifListAll(),
	count: () => notifCount(),
	acknowledge,
	acknowledgeAll: (ids: string[]) => Promise.all(ids.map(acknowledge)),
	delete: (id: string) => notifDelete({ path: { id } }),
	clearAcknowledged: () => notifDeleteAcked(),
};
