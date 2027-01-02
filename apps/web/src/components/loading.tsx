import { LoaderCircle } from "lucide-react";

export function Loading({ message = "Loading…" }: { message?: string }) {
	return (
		<div className="bg-background fixed inset-0 z-50 flex flex-col items-center justify-center gap-4">
			<LoaderCircle className="text-primary size-8 animate-spin" />
			<p className="text-sm font-medium">{message}</p>
		</div>
	);
}
