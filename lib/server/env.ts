import "server-only";
import { z } from "zod";

const serverEnvSchema = z.object({
  GO_API_BASE: z.string().url().default("http://127.0.0.1:8080"),
});

/**
 * Single source of truth for server-only environment variables.
 */
export function getGoApiBase(): string {
  const parsed = serverEnvSchema.parse({
    GO_API_BASE: process.env.GO_API_BASE,
  });
  return parsed.GO_API_BASE.replace(/\/+$/, "");
}
