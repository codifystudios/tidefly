import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";
import { Terminal } from "@xterm/xterm";
import { useEffect, useRef, useState } from "react";

import "@xterm/xterm/css/xterm.css";
import { Button } from "@/components/ui/button.tsx";
import { containersApi } from "@/lib/api/v1/containers/index.ts";

import { Console } from "./console.tsx";

type Props = { containerId: string; status: string; worker?: string };
type State = "connecting" | "connected" | "exited" | "disconnected";

function Session({
	containerId,
	worker,
	onState,
	onShell,
}: Omit<Props, "status"> & {
	onState: (state: State) => void;
	onShell: (shell: string) => void;
}) {
	const element = useRef<HTMLDivElement>(null);

	useEffect(() => {
		if (!element.current) return;
		const term = new Terminal({
			theme: { background: "#0b121e" },
			fontFamily: '"JetBrains Mono", Menlo, monospace',
			fontSize: 13,
			cursorBlink: true,
			scrollback: 5000,
		});
		const fit = new FitAddon();
		term.loadAddon(fit);
		term.loadAddon(new WebLinksAddon());
		term.open(element.current);
		fit.fit();

		onState("connecting");
		let exited = false;
		const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
		const ws = new WebSocket(
			`${protocol}//${window.location.host}${containersApi.execUrl(containerId, worker)}`
		);
		const send = (message: object) => {
			if (ws.readyState === WebSocket.OPEN) ws.send(JSON.stringify(message));
		};
		const resize = () => send({ type: "resize", cols: term.cols, rows: term.rows });

		ws.onopen = () => {
			onState("connected");
			resize();
		};
		ws.onmessage = (event: MessageEvent<string>) => {
			try {
				const message = JSON.parse(event.data) as { type: string; data: string };
				if (message.type === "output") term.write(message.data);
				if (message.type === "shell") onShell(message.data.split("/").pop() ?? message.data);
				if (message.type === "exit") {
					exited = true;
					onState("exited");
					term.write("\r\n[process exited]\r\n");
				}
			} catch {
				// Not a message of the session.
			}
		};
		ws.onclose = () => onState(exited ? "exited" : "disconnected");
		ws.onerror = () => term.write("\r\n[connection error]\r\n");
		term.onData((data) => send({ type: "input", data }));

		const observer = new ResizeObserver(() => {
			fit.fit();
			resize();
		});
		observer.observe(element.current);

		return () => {
			observer.disconnect();
			ws.onclose = null;
			ws.onmessage = null;
			// The plane ends the session on this, a proxy may not pass on the close.
			send({ type: "close" });
			ws.close(1000, "tab closed");
			term.dispose();
		};
	}, [containerId, worker, onState, onShell]);

	return <div ref={element} className="h-full w-full p-2" />;
}

export default function ContainerTerminal({ containerId, status, worker }: Props) {
	const running = status === "running";
	const [state, setState] = useState<State>("disconnected");
	const [shell, setShell] = useState("bash → sh");
	const [session, setSession] = useState(0);

	return (
		<Console
			title={
				<>
					<span>exec</span>
					<span className={state === "connected" ? "text-success" : "text-muted-foreground"}>
						{state}
					</span>
				</>
			}
			action={
				running &&
				(state === "exited" || state === "disconnected") && (
					<Button variant="outline" size="xs" onClick={() => setSession((n) => n + 1)}>
						Reconnect
					</Button>
				)
			}
			footer={
				<span>
					● {status} | {shell}
				</span>
			}
		>
			<div className="h-120">
				{running ? (
					<Session
						key={session}
						containerId={containerId}
						worker={worker}
						onState={setState}
						onShell={setShell}
					/>
				) : (
					<p className="flex h-full items-center justify-center text-muted-foreground">
						Start the container to open a terminal
					</p>
				)}
			</div>
		</Console>
	);
}
