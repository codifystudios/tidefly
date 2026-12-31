import type { ContainerStatus } from "#lib/api/v1/types/index.ts";

export const statusDot: Record<ContainerStatus, string> = {
	running: "#22c55e",
	stopped: "#6b7280",
	exited: "#6b7280",
	dead: "#ef4444",
	paused: "#f59e0b",
	restarting: "#3b82f6",
	created: "#3b82f6",
	unknown: "#6b7280",
};

export const statusColor: Record<ContainerStatus, string> = {
	running: "text-green-500",
	stopped: "text-muted-foreground",
	exited: "text-muted-foreground",
	dead: "text-red-500",
	paused: "text-yellow-500",
	restarting: "text-blue-400",
	created: "text-blue-500",
	unknown: "text-muted-foreground",
};

export function hiddenNetwork(name: string) {
	return ["bridge", "host", "none"].includes(name);
}
