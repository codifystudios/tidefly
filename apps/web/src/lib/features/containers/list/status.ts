import type { ContainerStatus } from "@/lib/api/v1/types/index.ts";

export const statusColor: Record<ContainerStatus, string> = {
	running: "text-success",
	stopped: "text-muted-foreground",
	exited: "text-muted-foreground",
	dead: "text-destructive",
	paused: "text-warning",
	restarting: "text-info",
	created: "text-info",
	unknown: "text-muted-foreground",
};

export function hiddenNetwork(name: string) {
	return ["bridge", "host", "none"].includes(name);
}
