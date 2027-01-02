import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { Panel } from "@/components/panel.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Checkbox } from "@/components/ui/checkbox.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";
import { backupApi } from "@/lib/api/v1/backup/index.ts";

export type S3Config = Awaited<ReturnType<typeof backupApi.getConfig>>;

const fields = [
	{ key: "endpoint", label: "Endpoint", placeholder: "s3.amazonaws.com" },
	{ key: "bucket", label: "Bucket", placeholder: "my-tidefly-backups" },
	{ key: "access_key", label: "Access Key", placeholder: "Enter to save" },
	{ key: "secret_key", label: "Secret Key", placeholder: "Enter to save" },
	{ key: "region", label: "Region", placeholder: "us-east-1" },
	{ key: "prefix", label: "Prefix", placeholder: "backups" },
] as const;

export function S3Settings({ config }: { config: S3Config }) {
	const queries = useQueryClient();
	const [form, setForm] = useState({
		endpoint: config.endpoint,
		bucket: config.bucket,
		region: config.region || "us-east-1",
		prefix: config.prefix || "backups",
		// The plane never sends the keys back, and wants both with every save.
		access_key: "",
		secret_key: "",
		use_ssl: config.configured ? config.use_ssl : true,
		path_style: config.path_style,
	});
	const save = useMutation({
		mutationFn: () => backupApi.saveConfig(form),
		onSuccess: async () => {
			await queries.invalidateQueries({ queryKey: ["backups-config"] });
			toast.success("S3 config saved");
		},
		onError: (error) => toast.error(error.message),
	});
	const test = useMutation({
		mutationFn: () => backupApi.testConnection(),
		onSuccess: (data) => (data.ok ? toast.success : toast.error)(data.message),
		onError: (error) => toast.error(error.message),
	});

	return (
		<Panel
			title="S3 Storage"
			action={config.configured && <Badge variant="outline">Configured</Badge>}
		>
			<form
				className="space-y-3"
				onSubmit={(e) => {
					e.preventDefault();
					save.mutate();
				}}
			>
				<div className="grid gap-3 sm:grid-cols-2">
					{fields.map(({ key, label, placeholder }) => (
						<div key={key} className="space-y-1">
							<Label htmlFor={`s3-${key}`}>{label}</Label>
							<Input
								id={`s3-${key}`}
								type={key === "secret_key" ? "password" : "text"}
								autoComplete={key === "secret_key" ? "new-password" : "off"}
								required={key !== "region" && key !== "prefix"}
								placeholder={placeholder}
								value={form[key]}
								onChange={(e) => setForm({ ...form, [key]: e.target.value })}
							/>
						</div>
					))}
				</div>
				<div className="flex gap-4">
					<Label>
						<Checkbox
							checked={form.use_ssl}
							onCheckedChange={(use_ssl) => setForm({ ...form, use_ssl })}
						/>
						Use SSL
					</Label>
					<Label>
						<Checkbox
							checked={form.path_style}
							onCheckedChange={(path_style) => setForm({ ...form, path_style })}
						/>
						Path-style (Minio)
					</Label>
				</div>
				<div className="flex justify-between">
					{/* The test uses what is stored. */}
					<Button
						type="button"
						variant="outline"
						disabled={!config.configured || test.isPending}
						onClick={() => test.mutate()}
					>
						Test Connection
					</Button>
					<Button type="submit" disabled={save.isPending}>
						Save
					</Button>
				</div>
			</form>
		</Panel>
	);
}
