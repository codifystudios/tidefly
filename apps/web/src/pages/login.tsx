import { useLogin } from "@refinedev/core";
import { useState, type FormEvent } from "react";

import { Button } from "@/components/ui/button.tsx";
import {
	Card,
	CardContent,
	CardDescription,
	CardHeader,
	CardTitle,
} from "@/components/ui/card.tsx";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field.tsx";
import { Input } from "@/components/ui/input.tsx";
import type { LoginPayload } from "@/lib/api/v1/types/index.ts";
import mascot from "@/lib/assets/tidefly_mascot_icon.svg";

export default function Login() {
	const { mutate: login, isPending, data } = useLogin<LoginPayload>();
	const [email, setEmail] = useState("");
	const [password, setPassword] = useState("");

	function submit(event: FormEvent) {
		event.preventDefault();
		login({ email, password });
	}

	return (
		<div className="flex min-h-svh flex-col items-center justify-center gap-6 p-6">
			<div className="flex items-center gap-2 font-medium">
				<img src={mascot} alt="" className="size-10 rounded-md" />
				Tidefly
			</div>
			<Card className="w-full max-w-sm">
				<CardHeader>
					<CardTitle>
						<h1>Login to your account</h1>
					</CardTitle>
					<CardDescription>Enter your email below to login to your account</CardDescription>
				</CardHeader>
				<CardContent>
					<form onSubmit={submit}>
						<FieldGroup>
							{data?.success === false && (
								<p role="alert" className="text-sm text-destructive">
									{data.error?.message}
								</p>
							)}
							<Field>
								<FieldLabel htmlFor="email">Email</FieldLabel>
								<Input
									id="email"
									type="email"
									placeholder="m@example.com"
									required
									value={email}
									onChange={(e) => setEmail(e.target.value)}
								/>
							</Field>
							<Field>
								<FieldLabel htmlFor="password">Password</FieldLabel>
								<Input
									id="password"
									type="password"
									required
									value={password}
									onChange={(e) => setPassword(e.target.value)}
								/>
							</Field>
							<Button type="submit" disabled={isPending} className="w-full">
								{isPending ? "Logging in…" : "Login"}
							</Button>
						</FieldGroup>
					</form>
				</CardContent>
			</Card>
		</div>
	);
}
