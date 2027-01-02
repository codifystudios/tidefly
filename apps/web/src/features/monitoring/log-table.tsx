import type { ReactNode } from "react";

import { Button } from "@/components/ui/button.tsx";
import { Card } from "@/components/ui/card.tsx";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@/components/ui/table.tsx";
import { formatDateTime } from "@/lib/format.ts";

type Props = {
	columns: string[];
	rows: { key: string; cells: ReactNode[] }[];
	empty: string;
	error?: Error | null;
	// How many more there are to load.
	more?: number;
	onMore?: () => void;
};

export function LogTable({ columns, rows, empty, error, more = 0, onMore }: Props) {
	return (
		<Card className="py-0">
			<Table className="font-mono">
				<TableHeader>
					<TableRow>
						{columns.map((c) => (
							<TableHead key={c}>{c}</TableHead>
						))}
					</TableRow>
				</TableHeader>
				<TableBody>
					{(error || rows.length === 0) && (
						<TableRow>
							<TableCell
								colSpan={columns.length}
								className={`py-10 text-center ${error ? "text-destructive" : "text-muted-foreground"}`}
							>
								{error ? error.message : empty}
							</TableCell>
						</TableRow>
					)}
					{rows.map((row) => (
						<TableRow key={row.key}>
							{row.cells.map((cell, i) => (
								<TableCell key={columns[i]} className="max-w-xl truncate">
									{cell}
								</TableCell>
							))}
						</TableRow>
					))}
				</TableBody>
			</Table>
			{more > 0 && (
				<Button variant="ghost" onClick={onMore}>
					Load more ({more} remaining)
				</Button>
			)}
		</Card>
	);
}

export const date = (value: string | undefined) => {
	const parsed = new Date(value ?? "");
	return Number.isNaN(parsed.getTime()) ? "—" : formatDateTime(parsed);
};
