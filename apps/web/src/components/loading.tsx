import { LoaderCircle } from "lucide-react";

export function Loading({ message = "Loading…" }: { message?: string }) {
	return (
		<div className="fixed inset-0 z-50 flex flex-col items-center justify-center gap-4 bg-background">
			<LoaderCircle className="size-8 animate-spin text-primary" />
			<p className="text-sm font-medium">{message}</p>
		</div>
	);
}
