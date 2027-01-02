import { useState } from "react";

import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import type { TemplateSummary } from "@/lib/api/v1/types/index.ts";

const labels: Record<string, string> = {
	database: "Databases",
	cache: "Caches",
	messaging: "Messaging",
	devtools: "Dev Tools",
	utilities: "Utilities",
	automation: "Automation",
	monitoring: "Monitoring",
	auth: "Auth",
};

type Props = {
	summaries: TemplateSummary[];
	disabled: boolean;
	onSelect: (slug: string) => void;
};

export function Picker({ summaries, disabled, onSelect }: Props) {
	const [search, setSearch] = useState("");
	const [category, setCategory] = useState<string | null>(null);

	const categories = [...new Set(summaries.map((t) => t.category))].sort();
	const needle = search.toLowerCase();
	const shown = summaries.filter(
		(t) =>
			(!category || t.category === category) &&
			[t.name, t.description, ...(t.tags ?? [])].some((s) => s.toLowerCase().includes(needle))
	);

	return (
		<>
			<div className="flex flex-wrap gap-2">
				<Input
					className="max-w-xs"
					placeholder="Search templates..."
					value={search}
					onChange={(e) => setSearch(e.target.value)}
				/>
				{[null, ...categories].map((c) => (
					<Button
						key={c ?? "all"}
						variant={category === c ? "default" : "outline"}
						aria-pressed={category === c}
						onClick={() => setCategory(c)}
					>
						{c ? (labels[c] ?? c) : "All"}
					</Button>
				))}
			</div>
			{shown.length === 0 && (
				<p className="text-muted-foreground py-10 text-center">No templates found</p>
			)}
			{categories
				.filter((c) => shown.some((t) => t.category === c))
				.map((c) => (
					<div key={c} className="space-y-2">
						<h2 className="text-muted-foreground font-medium">{labels[c] ?? c}</h2>
						<div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
							{shown
								.filter((t) => t.category === c)
								.map((t) => (
									<button
										key={t.slug}
										type="button"
										disabled={disabled}
										onClick={() => onSelect(t.slug)}
										className="bg-card hover:border-primary/60 flex flex-col gap-2 rounded-md border p-4 text-left disabled:opacity-50"
									>
										<span className="text-sm font-medium">{t.name}</span>
										<span className="text-muted-foreground line-clamp-2">{t.description}</span>
										<span className="flex flex-wrap gap-1">
											{(t.tags ?? []).slice(0, 3).map((tag) => (
												<Badge key={tag} variant="secondary">
													{tag}
												</Badge>
											))}
										</span>
									</button>
								))}
						</div>
					</div>
				))}
		</>
	);
}
