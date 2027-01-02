import type * as gen from "@/lib/api/generated/types.gen.ts";

export type AdminUser = gen.UserResponse;
export type SystemSettings = gen.SystemSettings;
export type User = gen.CurrentUserResponse;
export type LoginPayload = gen.LoginInputBody;
export type AuthResponse = gen.MeOutputBody;
export type UserRole = AdminUser["role"];
