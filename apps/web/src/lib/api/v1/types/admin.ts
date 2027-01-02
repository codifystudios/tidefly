import type { Schemas } from "@/lib/api/typed.ts";

export type AdminUser = Schemas["UserResponse"];
export type SystemSettings = Schemas["SystemSettings"];
export type User = Schemas["CurrentUserResponse"];
export type LoginPayload = Schemas["LoginInputBody"];
export type AuthResponse = Schemas["MeOutputBody"];
export type UserRole = AdminUser["role"];
