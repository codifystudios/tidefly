import type { ReactNode } from "react";

import { Card, CardAction, CardContent, CardHeader, CardTitle } from "@/components/ui/card.tsx";

type Props = { title: ReactNode; action?: ReactNode; className?: string; children: ReactNode };

export function Panel({ title, action, className, children }: Props) {
	return (
		<Card className={className}>
			<CardHeader className="border-b">
				<CardTitle>
					<h2>{title}</h2>
				</CardTitle>
				{action && <CardAction>{action}</CardAction>}
			</CardHeader>
			<CardContent className="space-y-3">{children}</CardContent>
		</Card>
	);
}

export function Detail({ label, children }: { label: string; children: ReactNode }) {
	return (
		<div className="flex justify-between gap-4">
			<span className="text-muted-foreground">{label}</span>
			<span className="truncate">{children}</span>
		</div>
	);
}
