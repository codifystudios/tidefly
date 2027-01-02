import type { ResourceLimits } from "@/lib/api/v1/types/containers.ts";
import type { DeployStrategy } from "@/lib/api/v1/types/index.ts";

export const restartPolicies: {
	value: NonNullable<ResourceLimits["restart_policy"]>;
	label: string;
	detail: string;
}[] = [
	{ value: "no", label: "No", detail: "Stays stopped after it exits." },
	{ value: "always", label: "Always", detail: "Restarts every time it stops." },
	{ value: "on-failure", label: "On Failure", detail: "Restarts only after a crash." },
	{
		value: "unless-stopped",
		label: "Unless Stopped",
		detail: "Restarts unless you stopped it. Best for most services.",
	},
];

export const deployStrategies: { value: DeployStrategy; label: string; detail: string }[] = [
	{
		value: "rolling",
		label: "Rolling",
		detail: "Updates one replica at a time, the service stays online.",
	},
	{
		value: "recreate",
		label: "Recreate",
		detail: "Stops all instances, then starts the new version. A short outage.",
	},
	{
		value: "blue-green",
		label: "Blue / Green",
		detail: "Starts the new version next to the old one and switches at once.",
	},
];

export const memoryPresets = [
	{ label: "∞", value: 0 },
	{ label: "128 MB", value: 128 },
	{ label: "256 MB", value: 256 },
	{ label: "512 MB", value: 512 },
	{ label: "1 GB", value: 1024 },
	{ label: "2 GB", value: 2048 },
	{ label: "4 GB", value: 4096 },
];

export const cpuPresets = [
	{ label: "∞", value: 0 },
	{ label: "0.25", value: 0.25 },
	{ label: "0.5", value: 0.5 },
	{ label: "1", value: 1 },
	{ label: "2", value: 2 },
	{ label: "4", value: 4 },
];

export function formatMemory(mb: number) {
	if (mb === 0) return "Unlimited";
	if (mb >= 1024) return `${(mb / 1024).toFixed(1)} GB`;
	return `${mb} MB`;
}
