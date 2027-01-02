import { CircleArrowUp } from "lucide-react";
import { useEffect, useState } from "react";

import { Badge } from "@/components/ui/badge.tsx";
import { Button } from "@/components/ui/button.tsx";
import {
	Dialog,
	DialogContent,
	DialogDescription,
	DialogHeader,
	DialogTitle,
	DialogTrigger,
} from "@/components/ui/dialog.tsx";
import { ApiError } from "@/lib/api/client.ts";
import { systemApi } from "@/lib/api/v1/system/index.ts";
import { live } from "@/lib/live.ts";
import { useDashboard } from "@/providers/dashboard.ts";

const names: Record<string, string> = {
	plane: "Plane (Backend)",
	ui: "Dashboard (UI)",
	agent: "Agent",
	traefik: "Traefik (Proxy)",
};

type Event = { deploy_id: string; step?: string; message?: string; error?: string };

type State = {
	phase: "idle" | "updating" | "done" | "failed";
	// The plane replaces itself, so only /health tells when it is back.
	waiting: boolean;
	log: string[];
	error?: string;
};

const idle: State = { phase: "idle", waiting: false, log: [] };

const every = 1000;
const patience = 90_000;

function useUpdate() {
	const [state, setState] = useState(idle);

	useEffect(() => {
		const on = (type: string, change: (event: Event, old: State) => Partial<State>) =>
			live.on<Event>(type, (event) => {
				if (event.deploy_id === "system-update") {
					setState((old) => ({ ...old, ...change(event, old) }));
				}
			});
		const off = [
			on("deploy.progress", (e, old) => ({
				log: [...old.log.slice(-19), e.message ?? ""],
				waiting: old.waiting || (old.phase === "updating" && e.step === "restarting"),
			})),
			on("deploy.done", () => ({ phase: "done", waiting: false })),
			on("deploy.failed", (e) => ({ phase: "failed", waiting: false, error: e.error })),
		];
		return () => off.forEach((stop) => stop());
	}, []);

	useEffect(() => {
		if (!state.waiting) return;
		const started = Date.now();
		// The old plane still answers after it announced the restart.
		let down = false;
		let timer = setTimeout(async function probe() {
			try {
				const { ok } = await fetch("/health", { cache: "no-store" });
				if (ok && down) {
					setState((old) => ({ ...old, phase: "done", waiting: false }));
					return;
				}
				down ||= !ok;
			} catch {
				down = true;
			}
			if (Date.now() - started > patience) {
				const error = "Could not confirm the restart. Reload the page to see the version.";
				setState((old) => ({ ...old, phase: "failed", waiting: false, error }));
				return;
			}
			timer = setTimeout(probe, every);
		}, every);
		return () => clearTimeout(timer);
	}, [state.waiting]);

	// The new dashboard comes with a reload.
	useEffect(() => {
		if (state.phase !== "done") return;
		const timer = setTimeout(() => window.location.reload(), 1500);
		return () => clearTimeout(timer);
	}, [state.phase]);

	async function start() {
		setState({ ...idle, phase: "updating" });
		try {
			await systemApi.triggerUpdate();
		} catch (e) {
			// The restart drops the request; any other answer is a refusal.
			if (e instanceof ApiError && ![502, 503, 504].includes(e.status)) {
				setState({ ...idle, phase: "failed", error: e.message });
			} else {
				setState((old) => ({ ...old, waiting: true }));
			}
		}
	}

	return { ...state, start };
}

const titles = {
	idle: "Updates Available",
	updating: "Updating",
	done: "Update complete",
	failed: "Update failed",
};

export function UpdateDialog() {
	const { data } = useDashboard();
	const { phase, log, error, start } = useUpdate();
	const components = data.version?.components ?? [];
	const outdated = components.filter((c) => c.update_available);
	const notes = outdated.find((c) => c.changelog)?.changelog;
	if (!data.version?.any_update_available && phase === "idle") return null;

	return (
		<Dialog>
			<DialogTrigger render={<Button variant="outline" size="sm" />}>
				<CircleArrowUp /> {phase === "idle" ? "Update" : titles[phase]}
			</DialogTrigger>
			<DialogContent className="flex max-h-[85vh] flex-col sm:max-w-2xl">
				<DialogHeader>
					<DialogTitle>{titles[phase]}</DialogTitle>
					<DialogDescription>
						{phase === "done"
							? "The page reloads shortly."
							: phase === "updating"
								? "Do not close this page."
								: (error ?? `${outdated.length} of ${components.length} components have updates`)}
					</DialogDescription>
				</DialogHeader>
				{phase === "updating" ? (
					<div className="text-muted-foreground max-h-40 overflow-y-auto font-mono">
						{log.map((line, i) => (
							// eslint-disable-next-line react/no-array-index-key
							<p key={i}>{line}</p>
						))}
					</div>
				) : (
					<>
						{components.map((c) => (
							<div key={c.name} className="flex items-center gap-2 border-b pb-2">
								<span className="font-medium">{names[c.name] ?? c.name}</span>
								<span className="text-muted-foreground font-mono">
									{c.current}
									{c.update_available && ` → ${c.latest}`}
								</span>
								{c.prerelease && <Badge variant="outline">pre-release</Badge>}
								<span className="ml-auto">
									{c.update_available ? (
										<a className="underline" href={c.release_url} target="_blank" rel="noreferrer">
											Release
										</a>
									) : c.current === "unknown" ? (
										"Not running"
									) : (
										"Up to date"
									)}
								</span>
							</div>
						))}
						{notes && (
							<pre className="text-muted-foreground min-h-0 overflow-y-auto font-sans whitespace-pre-wrap">
								{notes}
							</pre>
						)}
					</>
				)}
				{phase !== "done" && outdated.length > 0 && (
					<Button disabled={phase === "updating"} onClick={() => void start()}>
						Update all
					</Button>
				)}
			</DialogContent>
		</Dialog>
	);
}
