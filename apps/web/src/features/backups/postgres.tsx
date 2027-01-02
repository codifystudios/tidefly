import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { Panel } from "@/components/panel.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { tokenStore } from "@/lib/api/client.ts";

const fields = [
	{ key: "db_name", label: "Database Name" },
	{ key: "db_host", label: "Host" },
	{ key: "db_port", label: "Port" },
	{ key: "db_user", label: "User" },
	{ key: "db_password", label: "Password" },
] as const;

type Form = Record<(typeof fields)[number]["key"], string>;

// The dump is the answer itself, so it does not go through the typed client.
async function download(form: Form) {
	const res = await fetch("/api/v1/backups/postgres/download", {
		method: "POST",
		headers: {
			"Content-Type": "application/json",
			Authorization: `Bearer ${tokenStore.get()}`,
		},
		credentials: "include",
		body: JSON.stringify(form),
	});
	if (!res.ok) {
		const problem = (await res.json().catch(() => ({}))) as { detail?: string };
		throw new Error(problem.detail ?? `HTTP ${res.status}`);
	}
	const url = URL.createObjectURL(await res.blob());
	const link = document.createElement("a");
	link.href = url;
	link.download = `${form.db_name}-${new Date().toISOString().slice(0, 10)}.dump`;
	link.click();
	URL.revokeObjectURL(url);
}

export function PostgresDump() {
	const [form, setForm] = useState<Form>({
		db_name: "",
		db_host: "localhost",
		db_port: "5432",
		db_user: "postgres",
		db_password: "",
	});
	const dump = useMutation({
		mutationFn: () => download(form),
		onSuccess: () => toast.success("Backup downloaded"),
		onError: (error) => toast.error(error.message),
	});

	return (
		<Panel title="Postgres Backup">
			<form
				className="space-y-3"
				onSubmit={(e) => {
					e.preventDefault();
					dump.mutate();
				}}
			>
				<p className="text-muted-foreground">Runs pg_dump and downloads the result.</p>
				<div className="grid gap-3 sm:grid-cols-2">
					{fields.map(({ key, label }) => (
						<div key={key} className="space-y-1">
							<Label htmlFor={key}>{label}</Label>
							<Input
								id={key}
								type={key === "db_password" ? "password" : "text"}
								required={key !== "db_host" && key !== "db_port"}
								value={form[key]}
								onChange={(e) => setForm({ ...form, [key]: e.target.value })}
							/>
						</div>
					))}
				</div>
				<div className="flex justify-end">
					<Button type="submit" disabled={dump.isPending}>
						{dump.isPending ? "Creating backup…" : "Download Backup"}
					</Button>
				</div>
			</form>
		</Panel>
	);
}
