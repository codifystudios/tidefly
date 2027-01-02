import { useState } from "react";

import { Panel } from "@/components/panel.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { Label } from "@/components/ui/label.tsx";

import { Check } from "./check.tsx";
import { useSaveSettings, type Settings } from "./use-settings.ts";

const none = { host: "", port: "587", username: "", password: "", from: "", tls: false };
// The mail catcher of the development setup.
const mailpit = { ...none, host: "mailpit", port: "1025", from: "noreply@tidefly-plane.local" };

export function Smtp({ settings }: { settings: Settings }) {
	const save = useSaveSettings();
	const configured = !!settings.smtp_host;
	const [form, setForm] = useState({
		host: settings.smtp_host ?? "",
		port: String(settings.smtp_port || 587),
		username: settings.smtp_username ?? "",
		// Never sent to the browser.
		password: "",
		from: settings.smtp_from ?? "",
		tls: settings.smtp_tls_enabled ?? false,
	});
	const patch = (values: typeof form) => ({
		smtp_host: values.host,
		smtp_port: Number(values.port),
		smtp_username: values.username,
		smtp_from: values.from,
		smtp_tls_enabled: values.tls,
	});

	const field = (key: "host" | "port" | "from" | "username" | "password", label: string) => ({
		id: `smtp-${key}`,
		"aria-label": label,
		value: form[key],
		onChange: (e: { target: { value: string } }) => setForm({ ...form, [key]: e.target.value }),
	});

	return (
		<Panel
			title="SMTP"
			action={<Badge variant="outline">{configured ? "Configured" : "Not set"}</Badge>}
		>
			<form
				className="space-y-3"
				onSubmit={(e) => {
					e.preventDefault();
					// An empty password keeps the stored one.
					save.mutate({ ...patch(form), ...(form.password && { smtp_password: form.password }) });
				}}
			>
				<div className="grid grid-cols-[1fr_6rem] gap-3">
					<div className="space-y-1">
						<Label htmlFor="smtp-host">Host</Label>
						<Input {...field("host", "Host")} placeholder="smtp.example.com" />
					</div>
					<div className="space-y-1">
						<Label htmlFor="smtp-port">Port</Label>
						<Input {...field("port", "Port")} type="number" />
					</div>
				</div>
				<div className="space-y-1">
					<Label htmlFor="smtp-from">From Address</Label>
					<Input {...field("from", "From Address")} placeholder="noreply@example.com" />
				</div>
				<div className="space-y-1">
					<Label htmlFor="smtp-username">Username</Label>
					<Input {...field("username", "Username")} autoComplete="off" />
				</div>
				<div className="space-y-1">
					<Label htmlFor="smtp-password">Password</Label>
					<Input
						{...field("password", "Password")}
						type="password"
						autoComplete="new-password"
						placeholder={configured ? "Leave blank to keep the current one" : "Optional"}
					/>
				</div>
				<Check
					label="Enable TLS / STARTTLS"
					checked={form.tls}
					onChange={(tls) => setForm({ ...form, tls })}
				/>
				<div className="flex flex-wrap justify-between gap-2">
					<div className="flex gap-2">
						<Button type="button" variant="outline" onClick={() => setForm(mailpit)}>
							Use Mailpit
						</Button>
						{configured && (
							<Button
								type="button"
								variant="ghost"
								onClick={() => {
									setForm(none);
									save.mutate({ ...patch(none), smtp_password: "" });
								}}
							>
								Clear
							</Button>
						)}
					</div>
					<Button type="submit" disabled={save.isPending}>
						Save Changes
					</Button>
				</div>
			</form>
		</Panel>
	);
}
