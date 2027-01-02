import type { AuthProvider } from "@refinedev/core";

import { refreshAccessToken, tokenStore } from "@/lib/api/client.ts";
import { authApi } from "@/lib/api/v1/auth/index.ts";
import type { LoginPayload } from "@/lib/api/v1/types/index.ts";
import { live } from "@/lib/live.ts";

const failure = (error: unknown) => ({
	success: false,
	error: error instanceof Error ? error : new Error("The request failed"),
});

export const authProvider: AuthProvider = {
	login: async (payload: LoginPayload) => {
		try {
			await authApi.login(payload);
			return { success: true, redirectTo: "/dashboard" };
		} catch (error) {
			return failure(error);
		}
	},
	logout: async () => {
		try {
			await authApi.logout();
			live.disconnect();
			tokenStore.clear();
			// A new page, so that nothing of this account stays in memory.
			window.location.assign("/login");
			return { success: true };
		} catch (error) {
			return failure(error);
		}
	},
	// The refresh cookie answers this. Asking an API route would redirect on its
	// own and could loop on the login page.
	check: async () =>
		(tokenStore.get() ?? (await refreshAccessToken()))
			? { authenticated: true }
			: { authenticated: false, redirectTo: "/login" },
	onError: async (error) => ({ error }),
};
