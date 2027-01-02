import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { toast } from "sonner";

import { Panel } from "@/components/panel.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Input } from "@/components/ui/input.tsx";
import { adminApi } from "@/lib/api/v1/admin/index.ts";

import { Check } from "./check.tsx";
import { useSaveSettings, type Settings } from "./use-settings.ts";

const webhooks = [
	{ key: "slack", label: "Slack", placeholder: "https://hooks.slack.com/services/..." },
	{ key: "discord", label: "Discord", placeholder: "https://discord.com/api/webhooks/..." },
] as const;

const triggers = [
	{ key: "notify_on_deploy", label: "Successful deploy" },
	{ key: "notify_on_container_down", label: "Container down" },
	{ key: "notify_on_webhook_fail", label: "Webhook delivery failed" },
] as const;

export function Notifications({ settings }: { settings: Settings }) {
	const save = useSaveSettings();
	const [form, setForm] = useState({
		notifications_enabled: settings.notifications_enabled ?? false,
		external_notifications_enabled: settings.external_notifications_enabled ?? false,
		slack_webhook_url: settings.slack_webhook_url ?? "",
		discord_webhook_url: settings.discord_webhook_url ?? "",
		notify_on_deploy: settings.notify_on_deploy ?? true,
		notify_on_container_down: settings.notify_on_container_down ?? true,
		notify_on_webhook_fail: settings.notify_on_webhook_fail ?? true,
	});
	const set = (patch: Partial<typeof form>) => setForm({ ...form, ...patch });

	const test = useMutation({
		// The test uses what is stored.
		mutationFn: async (channel: string) => {
			await save.mutateAsync(form);
			await adminApi.testNotification(channel);
		},
		onSuccess: (_, channel) => toast.success(`Test sent via ${channel}`),
		onError: (error, channel) => toast.error(`Test via ${channel} failed: ${error.message}`),
	});

	return (
		<form
			className="space-y-4"
			onSubmit={(e) => {
				e.preventDefault();
				save.mutate(form);
			}}
		>
			<Panel title="Notifications">
				<Check
					label="In-app notifications"
					checked={form.notifications_enabled}
					onChange={(notifications_enabled) => set({ notifications_enabled })}
				>
					The bell in the dashboard
				</Check>
				<Check
					label="External alerts"
					checked={form.external_notifications_enabled}
					onChange={(external_notifications_enabled) => set({ external_notifications_enabled })}
				>
					Through Slack, Discord or email
				</Check>
			</Panel>
			{form.external_notifications_enabled && (
				<>
					<Panel title="Channels">
						{webhooks.map(({ key, label, placeholder }) => (
							<div key={key} className="space-y-1">
								<p className="flex items-center gap-2 font-medium">
									{label}
									<Badge variant="outline">
										{settings[`${key}_webhook_url`] ? "Configured" : "Not set"}
									</Badge>
								</p>
								<div className="flex gap-2">
									<Input
										aria-label={`${label} webhook URL`}
										className="font-mono"
										placeholder={placeholder}
										value={form[`${key}_webhook_url`]}
										onChange={(e) => set({ [`${key}_webhook_url`]: e.target.value })}
									/>
									<Button
										type="button"
										variant="outline"
										disabled={!form[`${key}_webhook_url`] || test.isPending}
										onClick={() => test.mutate(key)}
									>
										Test
									</Button>
								</div>
							</div>
						))}
						<div className="flex items-center justify-between">
							<p>
								<span className="font-medium">Email</span>
								<span className="text-muted-foreground ml-2">
									{settings.smtp_host ? "Uses the SMTP settings" : "Configure SMTP first"}
								</span>
							</p>
							{settings.smtp_host && (
								<Button
									type="button"
									variant="outline"
									disabled={test.isPending}
									onClick={() => test.mutate("email")}
								>
									Test
								</Button>
							)}
						</div>
					</Panel>
					<Panel title="Notify on">
						{triggers.map(({ key, label }) => (
							<Check
								key={key}
								label={label}
								checked={form[key]}
								onChange={(checked) => set({ [key]: checked })}
							/>
						))}
					</Panel>
				</>
			)}
			<div className="flex justify-end">
				<Button type="submit" disabled={save.isPending}>
					Save Changes
				</Button>
			</div>
		</form>
	);
}
