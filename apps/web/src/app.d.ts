import type { User } from "#lib/api/v1/types/index.ts";

declare global {
	namespace App {
		interface Locals {
			user: User;
		}
	}
}
