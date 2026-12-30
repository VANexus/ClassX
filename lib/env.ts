import { z } from "zod";

const publicEnvSchema = z.object({
  NEXT_PUBLIC_BASE_PATH: z.string().default(""),
});

/**
 * Single source of truth for client-safe public environment variables.
 * Static property access is required so Next.js/Turbopack inlines the value.
 */
export const publicEnv = publicEnvSchema.parse({
  NEXT_PUBLIC_BASE_PATH: process.env.NEXT_PUBLIC_BASE_PATH,
});

export function getPublicBasePath(): string {
  return publicEnv.NEXT_PUBLIC_BASE_PATH;
}
