import { defineConfig } from "vitest/config";

/**
 * Tests drive a real browser: one that takes a second alone takes many times
 * that while every core is busy with the other checks (E-032).
 */
export default defineConfig({ test: { testTimeout: 60_000, hookTimeout: 60_000 } });
