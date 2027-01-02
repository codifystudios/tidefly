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
		<div className="dark bg-background text-foreground overflow-hidden rounded-md border font-mono">
			<div className="bg-card flex items-center justify-between gap-3 border-b px-4 py-2">
				<div className="flex items-center gap-2">{title}</div>
				<div className="flex items-center gap-3">{action}</div>
			</div>
			{children}
			<div className="bg-card text-muted-foreground flex items-center justify-between gap-3 border-t px-4 py-2">
				{footer}
			</div>
		</div>
	);
}
