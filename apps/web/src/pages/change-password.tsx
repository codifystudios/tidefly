import { useQueryClient } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { toast } from "sonner";

import { Button } from "@/components/ui/button.tsx";
import {
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
} from "@/components/ui/card.tsx";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field.tsx";
import { Input } from "@/components/ui/input.tsx";
import { authChangePassword } from "@/lib/api/generated/sdk.gen.ts";

export default function ChangePassword() {
	const navigate = useNavigate();
	const queries = useQueryClient();
	const [currentPassword, setCurrent] = useState("");
	const [newPassword, setNew] = useState("");
	const [repeated, setRepeated] = useState("");
	const [saving, setSaving] = useState(false);

	const short = newPassword.length > 0 && newPassword.length < 8;
	const differs = repeated.length > 0 && repeated !== newPassword;
	const ready = !!currentPassword && newPassword.length >= 8 && repeated === newPassword;

	async function submit(event: FormEvent) {
		event.preventDefault();
		if (!ready || saving) return;
		setSaving(true);
		try {
			await authChangePassword({
				body: { current_password: currentPassword, new_password: newPassword },
			});
			// The overview still says that a new password is due.
			queries.removeQueries({ queryKey: ["dashboard"] });
			toast.success("Password changed successfully");
			await navigate("/dashboard");
		} catch (error) {
			toast.error(error instanceof Error ? error.message : "Failed to change password");
		} finally {
			setSaving(false);
		}
	}

	return (
		<div className="flex min-h-svh items-center justify-center p-6">
			<Card className="w-full max-w-sm">
				<CardHeader>
					<CardTitle>
						<h1>Set a new password</h1>
					</CardTitle>
					<CardDescription>Choose a new password for your account.</CardDescription>
				</CardHeader>
				<CardContent>
					<form onSubmit={(e) => void submit(e)}>
						<FieldGroup>
							<Field>
								<FieldLabel htmlFor="current">Current password</FieldLabel>
								<Input
									id="current"
									type="password"
									autoComplete="current-password"
									value={currentPassword}
									onChange={(e) => setCurrent(e.target.value)}
								/>
							</Field>
							<Field data-invalid={short}>
								<FieldLabel htmlFor="new">New password</FieldLabel>
								<Input
									id="new"
									type="password"
									autoComplete="new-password"
									placeholder="At least 8 characters"
									aria-invalid={short}
									value={newPassword}
									onChange={(e) => setNew(e.target.value)}
								/>
								{short && <FieldError>Must be at least 8 characters</FieldError>}
							</Field>
							<Field data-invalid={differs}>
								<FieldLabel htmlFor="repeated">Confirm new password</FieldLabel>
								<Input
									id="repeated"
									type="password"
									autoComplete="new-password"
									aria-invalid={differs}
									value={repeated}
									onChange={(e) => setRepeated(e.target.value)}
								/>
								{differs && <FieldError>Passwords do not match</FieldError>}
							</Field>
							<Button type="submit" disabled={!ready || saving} className="w-full">
								{saving ? "Saving…" : "Set new password"}
							</Button>
						</FieldGroup>
					</form>
				</CardContent>
			</Card>
		</div>
	);
}
