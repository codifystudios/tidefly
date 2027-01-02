import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Trash2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Confirm } from "@/components/confirm.tsx";
import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import { Card } from "@/components/ui/card.tsx";
import { Input } from "@/components/ui/input.tsx";
import {
	Table,
	TableBody,
	TableCell,
	TableHead,
	TableHeader,
	TableRow,
} from "@/components/ui/table.tsx";
import { CreateUserDialog, ResetPasswordDialog } from "@/features/users/password-dialogs.tsx";
import { UserProjects } from "@/features/users/user-projects.tsx";
import { adminApi } from "@/lib/api/v1/admin/index.ts";
import { formatDate } from "@/lib/format.ts";
import { useDashboard } from "@/providers/dashboard.ts";

export default function Users() {
	const { user } = useDashboard();
	const queries = useQueryClient();
	const query = useQuery({ queryKey: ["admin-users"], queryFn: () => adminApi.listUsers() });
	const [search, setSearch] = useState("");
	const change = useMutation({
		mutationFn: (run: () => Promise<unknown>) => run(),
		onSuccess: () => queries.invalidateQueries({ queryKey: ["admin-users"] }),
		onError: (error) => toast.error(error.message),
	});
	const needle = search.toLowerCase();
	const shown = (query.data?.users ?? []).filter((u) =>
		[u.name, u.email].some((text) => text.toLowerCase().includes(needle))
	);

	return (
		<div className="space-y-4">
			<h1 className="text-lg font-semibold">Users</h1>
			<div className="flex justify-between gap-3">
				<Input
					className="max-w-xs"
					placeholder="Search users…"
					value={search}
					onChange={(e) => setSearch(e.target.value)}
				/>
				<CreateUserDialog />
			</div>
			<Card className="py-0">
				<Table>
					<TableHeader>
						<TableRow>
							<TableHead>Name</TableHead>
							<TableHead className="hidden md:table-cell">Email</TableHead>
							<TableHead>Role</TableHead>
							<TableHead>Projects</TableHead>
							<TableHead className="hidden md:table-cell">Created</TableHead>
							<TableHead />
						</TableRow>
					</TableHeader>
					<TableBody>
						{shown.length === 0 && (
							<TableRow>
								<TableCell colSpan={6} className="py-10 text-center text-muted-foreground">
									{query.error?.message ?? (query.isPending ? "Loading…" : "No users found")}
								</TableCell>
							</TableRow>
						)}
						{shown.map((u) => (
							<TableRow key={u.id}>
								<TableCell className="font-medium">
									{u.name}
									{u.force_password_change && (
										<Badge variant="outline" className="ml-2 text-warning">
											Temp password
										</Badge>
									)}
								</TableCell>
								<TableCell className="hidden text-muted-foreground md:table-cell">
									{u.email}
								</TableCell>
								<TableCell>
									<Confirm
										trigger={
											<Button variant="outline" size="xs" aria-label={`Change role of ${u.name}`}>
												{u.role === "admin" ? "Admin" : "Member"}
											</Button>
										}
										title="Change role?"
										description={`Make ${u.name} ${u.role === "admin" ? "a member" : "an admin"}?`}
										action="Change role"
										disabled={change.isPending}
										onConfirm={() =>
											change.mutate(() =>
												adminApi.updateUser(u.id, { role: u.role === "admin" ? "member" : "admin" })
											)
										}
									/>
								</TableCell>
								<TableCell>{u.role === "member" ? <UserProjects user={u} /> : "All"}</TableCell>
								<TableCell className="hidden md:table-cell">{formatDate(u.created_at)}</TableCell>
								<TableCell className="text-right">
									<ResetPasswordDialog user={u} />
									{u.id !== user.id && (
										<Confirm
											trigger={
												<Button variant="ghost" size="icon-sm" aria-label={`Delete ${u.name}`}>
													<Trash2 />
												</Button>
											}
											title="Delete user?"
											description={`This permanently deletes ${u.name} (${u.email}).`}
											onConfirm={() => change.mutate(() => adminApi.deleteUser(u.id))}
										/>
									)}
								</TableCell>
							</TableRow>
						))}
					</TableBody>
				</Table>
			</Card>
		</div>
	);
}
