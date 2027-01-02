// Access token lives ONLY in memory — never in localStorage or sessionStorage.
// Refresh token lives in HttpOnly cookie — JS cannot read it (XSS-safe).
// On 401, we auto-refresh via cookie and retry the original request.

const API_BASE = import.meta.env.VITE_API_URL ?? "";

export class ApiError extends Error {
	constructor(
		message: string,
		public readonly status: number
	) {
		super(message);
		this.name = "ApiError";
	}
}

// ── In-memory token store ─────────────────────────────────────────────────────

let _accessToken: string | null = null;
let _refreshPromise: Promise<string | null> | null = null;

export const tokenStore = {
	get(): string | null {
		return _accessToken;
	},
	set(t: string): void {
		_accessToken = t;
	},
	clear(): void {
		_accessToken = null;
	},
};

// ── Refresh ───────────────────────────────────────────────────────────────────
// Singleton promise — prevents multiple parallel refresh calls.

export async function refreshAccessToken(): Promise<string | null> {
	if (_refreshPromise) return _refreshPromise;

	_refreshPromise = (async () => {
		try {
			const res = await fetch(`${API_BASE}/api/v1/auth/refresh`, {
				method: "POST",
				credentials: "include", // sends HttpOnly cookie automatically
			});

			if (!res.ok) {
				_accessToken = null;
				return null;
			}

			const data = await res.json();
			_accessToken = data.access_token;
			return _accessToken;
		} catch {
			_accessToken = null;
			return null;
		} finally {
			_refreshPromise = null;
		}
	})();

	return _refreshPromise;
}

// ── Requests ──────────────────────────────────────────────────────────────────

export const baseUrl = () => API_BASE || window.location.origin;

// What the plane expects of a URL: no empty parameters, and a colon or an at
// sign as it is, because the router would hand on the escape.
function target(url: string): string {
	const { origin, pathname, searchParams } = new URL(url);
	const path = pathname.replaceAll("%3A", ":").replaceAll("%40", "@");
	const query = new URLSearchParams([...searchParams].filter(([, value]) => value !== ""));
	const search = query.size > 0 ? `?${query}` : "";
	return `${origin === window.location.origin ? "" : origin}${path}${search}`;
}

// Sends a request signed in, and once more with a new token if it ran out.
export async function apiFetch(request: Request): Promise<Response> {
	const url = target(request.url);
	// Not request.body: Firefox does not have it.
	const body = (await request.text()) || undefined;
	const send = () =>
		fetch(url, {
			method: request.method,
			body,
			credentials: "include", // the refresh cookie on /auth/* routes
			headers: {
				...Object.fromEntries(request.headers),
				...(_accessToken && { Authorization: `Bearer ${_accessToken}` }),
			},
		});

	// A page may load data before anything else has fetched the token.
	if (!_accessToken) await refreshAccessToken();
	const response = await send();
	if (response.status !== 401) return checked(response);
	if (await refreshAccessToken()) return checked(await send());
	window.location.href = "/login";
	throw new ApiError("Session expired", 401);
}

type Problem = { detail?: string; message?: string; error?: string };

// A refusal of the plane becomes an ApiError; a lost connection stays as it is.
async function checked(response: Response): Promise<Response> {
	if (response.ok) return response;
	const problem = (await response.json().catch(() => ({}))) as Problem;
	const message = problem.detail ?? problem.message ?? problem.error;
	throw new ApiError(message ?? `HTTP ${response.status}`, response.status);
}
