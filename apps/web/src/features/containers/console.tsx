import type { ReactNode } from "react";

// Logs and the terminal look like a terminal, whatever the theme is.
export function Console({
	title,
	action,
	footer,
	children,
}: {
	title: ReactNode;
	action?: ReactNode;
	footer: ReactNode;
	children: ReactNode;
}) {
	return (
		<div className="dark overflow-hidden rounded-md border bg-background font-mono text-foreground">
			<div className="flex items-center justify-between gap-3 border-b bg-card px-4 py-2">
				<div className="flex items-center gap-2">{title}</div>
				<div className="flex items-center gap-3">{action}</div>
			</div>
			{children}
			<div className="flex items-center justify-between gap-3 border-t bg-card px-4 py-2 text-muted-foreground">
				{footer}
			</div>
		</div>
	);
}
