import { TriangleAlert } from "lucide-react";
import type { ReactNode } from "react";

export function Warning({ children }: { children: ReactNode }) {
	return (
		<div className="border-warning/30 bg-warning/10 text-warning flex items-start gap-2 rounded-md border px-3 py-2">
			<TriangleAlert className="mt-0.5 size-3.5 shrink-0" />
			<span>{children}</span>
		</div>
	);
}

const names: Record<string, string> = { cpu: "CPU", memory: "memory" };

export function LimitsNotice({ missing, subject }: { missing?: string[] | null; subject: string }) {
	const limits = (missing ?? []).map((m) => names[m] ?? m).join(" and ");
	if (!limits) return null;
	return (
		<Warning>
			{subject} does not enforce {limits} limits, because cgroups are not delegated to it. See
			docs/operations.md.
		</Warning>
	);
}
