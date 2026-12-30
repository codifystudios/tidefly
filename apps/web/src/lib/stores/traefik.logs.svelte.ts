import { tokenStore } from "#lib/api/client.ts";

export interface TraefikLogEntry {
	ts: string;
	level: string;
	logger: string;
	msg?: string;
	method?: string;
	uri?: string;
	proto?: string;
	host?: string;
	remote_addr?: string;
	user_agent?: string;
	status?: number;
	size?: number;
	duration?: number;
	error?: string;
}
function traefikLogsUrl(tail = 100): string {
	const token = tokenStore.get();
	const base = `/api/v1/system/traefik-logs?tail=${tail}`;
	return token ? `${base}&token=${encodeURIComponent(token)}` : base;
}

function createTraefikLogsStore() {
	let entries = $state<TraefikLogEntry[]>([]);
	let connected = $state(false);
	let error = $state<string | null>(null);
	let es: EventSource | null = null;
	const MAX = 500;

	function connect(tail = 100) {
		disconnect();
		error = null;

		es = new EventSource(traefikLogsUrl(tail));

		es.onopen = () => {
			connected = true;
			error = null;
		};

		es.onmessage = (e) => {
			try {
				const entry: TraefikLogEntry = JSON.parse(e.data);

				// Filter noise
				if (
					entry.msg?.includes("aborting with incomplete response") ||
					entry.msg?.includes("context canceled") ||
					entry.error?.includes("context canceled")
				) {
					return;
				}

				entries = [entry, ...entries].slice(0, MAX);
			} catch {}
		};

		es.addEventListener("ping", () => {
			// keepalive — no-op
		});

		es.addEventListener("error", (e: MessageEvent) => {
			try {
				const data = JSON.parse(e.data);
				error = data.error ?? "Unknown error";
			} catch {}
		});

		es.onerror = () => {
			connected = false;
			// EventSource auto-reconnects — don't close
		};
	}

	function disconnect() {
		es?.close();
		es = null;
		connected = false;
	}

	function clear() {
		entries = [];
	}

	return {
		get entries() {
			return entries;
		},
		get connected() {
			return connected;
		},
		get error() {
			return error;
		},
		connect,
		disconnect,
		clear,
	};
}

export const traefikLogsStore = createTraefikLogsStore();
