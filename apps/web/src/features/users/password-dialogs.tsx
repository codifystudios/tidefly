import { useMutation, useQueryClient } from "@tanstack/react-query";
import { KeyRound } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Choice } from "@/components/choice.tsx";
import { CopyField } from "@/components/copy-field.tsx";
import { Button } from "@/components/ui/button.tsx";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
	DialogTrigger,
} from "@/components/ui/dialog.tsx";
import { Input } from "@/components/ui/input.tsx";
import { adminApi } from "@/lib/api/v1/admin/index.ts";
import type { AdminUser, UserRole } from "@/lib/api/v1/types/index.ts";

function Temporary({ password }: { password: string }) {
	return (
		<>
			<p className="text-warning">Share it securely. It must be changed at the next sign-in.</p>
			<CopyField label="Temporary password" value={password} />
		</>
	);
}

export function CreateUserDialog() {
	const queries = useQueryClient();
	const [open, setOpen] = useState(false);
	const [name, setName] = useState("");
	const [email, setEmail] = useState("");
	const [role, setRole] = useState<UserRole>("member");
	const create = useMutation({
		mutationFn: () => adminApi.createUser({ email, name, role }),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["admin-users"] }),
		onError: (error) => toast.error(error.message),
	});

	return (
		<Dialog
			open={open}
			onOpenChange={(next) => {
				setOpen(next);
				if (next) {
					setName("");
					setEmail("");
					setRole("member");
					create.reset();
				}
			}}
		>
			<DialogTrigger render={<Button />}>New User</DialogTrigger>
			<DialogContent>
				<DialogHeader>
					<DialogTitle>New User</DialogTitle>
					<DialogDescription>A temporary password is generated.</DialogDescription>
				</DialogHeader>
				{create.data ? (
					<Temporary password={create.data.temp_password} />
				) : (
					<form
						className="space-y-3"
						onSubmit={(e) => {
							e.preventDefault();
							create.mutate();
						}}
					>
						<Input
							aria-label="Full name"
							placeholder="Jane Doe"
							required
							value={name}
							onChange={(e) => setName(e.target.value)}
						/>
						<Input
							aria-label="Email"
							type="email"
							placeholder="jane@example.com"
							required
							value={email}
							onChange={(e) => setEmail(e.target.value)}
						/>
						<Choice
							id="role"
							aria-label="Role"
							className="w-full"
							value={role}
							onChange={(next) => setRole(next as UserRole)}
							options={[
								{ value: "member", label: "Member" },
								{ value: "admin", label: "Admin" },
							]}
						/>
						<Button type="submit" disabled={create.isPending}>
							Create User
						</Button>
					</form>
				)}
			</DialogContent>
		</Dialog>
	);
}

export function ResetPasswordDialog({ user }: { user: AdminUser }) {
	const [open, setOpen] = useState(false);
	const reset = useMutation({
		mutationFn: () => adminApi.resetUserPassword(user.id),
		onError: (error) => toast.error(error.message),
	});

	return (
		<Dialog
			open={open}
			onOpenChange={(next) => {
				setOpen(next);
				if (next) reset.reset();
			}}
		>
			<DialogTrigger
				render={
					<Button variant="ghost" size="icon-sm" aria-label={`Reset password of ${user.name}`} />
				}
			>
				<KeyRound />
			</DialogTrigger>
			<DialogContent>
				<DialogHeader>
					<DialogTitle>Reset Password</DialogTitle>
					<DialogDescription>
						{user.name} ({user.email}). The current password stops working at once.
					</DialogDescription>
				</DialogHeader>
				{reset.data ? (
					<Temporary password={reset.data.temp_password} />
				) : (
					<Button variant="destructive" disabled={reset.isPending} onClick={() => reset.mutate()}>
						Reset Password
					</Button>
				)}
			</DialogContent>
		</Dialog>
	);
}
