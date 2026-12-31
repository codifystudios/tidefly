import { refreshAccessToken, tokenStore } from "#lib/api/client.js";
import { authApi } from "#lib/api/v1/auth/index.ts";
import type { LoginPayload, User } from "#lib/api/v1/types/index.ts";

function createAuthStore() {
	let user = $state<User | null>(null);
	let loading = $state(false);
	let initialized = $state(false);
	let hasToken = $state(false);

	return {
		get user() {
			return user;
		},
		get loading() {
			return loading;
		},
		get mustChangePassword() {
			return user?.force_password_change === true;
		},
		get isAdmin() {
			return user?.role === "admin";
		},
		get projectIds(): string[] {
			return user?.project_ids ?? [];
		},
		hasProjectAccess(projectId: string): boolean {
			if (!user) return false;
			if (user.role === "admin") return true;
			return (user.project_ids ?? []).includes(projectId);
		},
		setUser(u: User) {
			user = u;
			hasToken = true;
			initialized = true;
		},
		async init() {
			if (initialized) return;
			loading = true;
			hasToken = (tokenStore.get() ?? (await refreshAccessToken())) !== null;
			if (!hasToken) user = null;
			loading = false;
			initialized = true;
		},
		async refresh() {
			loading = true;
			try {
				const res = await authApi.me();
				user = res.user;
			} catch {
				user = null;
			} finally {
				loading = false;
			}
		},
		async login(payload: LoginPayload) {
			loading = true;
			try {
				await authApi.login(payload);
				window.location.assign("/dashboard");
			} catch (e) {
				loading = false;
				throw e;
			}
		},
		async logout() {
			loading = true;
			try {
				await authApi.logout();
			} finally {
				user = null;
				hasToken = false;
				loading = false;
				initialized = false;
				tokenStore.clear();
				window.location.href = "/login";
			}
		},
		get isAuthenticated() {
			return initialized && hasToken;
		},
	};
}

export const auth = createAuthStore();
