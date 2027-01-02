import { useQuery } from "@tanstack/react-query";
import { Plus, Trash2 } from "lucide-react";

import { NativeSelect } from "@/components/native-select.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { projectsApi } from "@/lib/api/v1/projects/index.ts";
import { newRow, type Row } from "@/lib/features/containers/env.ts";

type Props = {
	rows: Row[];
	onChange: (rows: Row[]) => void;
	// Without a project there are no secrets to choose from.
	projectId: string;
};

export function EnvEditor({ rows, onChange, projectId }: Props) {
	const secrets = useQuery({
		queryKey: ["secrets", projectId],
		queryFn: () => projectsApi.listSecrets(projectId),
		enabled: projectId !== "",
	});
	const set = (id: number, next: Partial<Row>) =>
		onChange(rows.map((r) => (r.id === id ? { ...r, ...next } : r)));

	return (
		<div className="space-y-2">
			{rows.map((row) => (
				<div key={row.id} className="flex gap-2">
					<Input
						className="w-56 font-mono"
						aria-label="Variable name"
						value={row.name}
						onChange={(e) => set(row.id, { name: e.target.value })}
					/>
					<NativeSelect
						aria-label={`Kind of ${row.name}`}
						value={row.secret ? "secret" : "value"}
						onChange={(e) => set(row.id, { secret: e.target.value === "secret", text: "" })}
					>
						<option value="value">Value</option>
						<option value="secret" disabled={!projectId}>
							Secret
						</option>
					</NativeSelect>
					{row.secret ? (
						<NativeSelect
							className="flex-1 font-mono"
							aria-label={`Secret for ${row.name}`}
							value={row.text}
							onChange={(e) => set(row.id, { text: e.target.value })}
						>
							<option value="" disabled>
								Choose a secret
							</option>
							{(secrets.data ?? []).map((s) => (
								<option key={s.name} value={s.name}>
									{s.name}
								</option>
							))}
						</NativeSelect>
					) : (
						<Input
							className="flex-1 font-mono"
							aria-label={`Value of ${row.name}`}
							value={row.text}
							onChange={(e) => set(row.id, { text: e.target.value })}
						/>
					)}
					<Button
						type="button"
						variant="ghost"
						size="icon"
						aria-label={`Remove ${row.name}`}
						onClick={() => onChange(rows.filter((r) => r.id !== row.id))}
					>
						<Trash2 />
					</Button>
				</div>
			))}
			<Button type="button" variant="outline" onClick={() => onChange([...rows, newRow()])}>
				<Plus /> Add variable
			</Button>
		</div>
	);
}
