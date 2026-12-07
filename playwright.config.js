import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { defineConfig } from "@playwright/test";

const port = process.env.E2E_PORT || "18090";
const baseURL = `http://127.0.0.1:${port}`;
const dbDir = fs.mkdtempSync(path.join(os.tmpdir(), "wa-reminder-e2e-"));

export default defineConfig({
  testDir: "./web/e2e",
  timeout: 30_000,
  expect: { timeout: 5_000 },
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"]],
  use: {
    baseURL,
    trace: "on-first-retry",
  },
  webServer: {
    command: "go run ./cmd/api",
    url: `${baseURL}/`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: {
      PORT: port,
      DB_PATH: process.env.E2E_DB_PATH || path.join(dbDir, "e2e.db"),
      ADMIN_USERNAME: "admin",
      ADMIN_PASSWORD_HASH: "$2a$10$GQY9v0RJ0xRSMnoaCte2T.it0FUWsGpGcM6r1IYu9LOy13RY5LOVe",
      JWT_SECRET: "e2e-test-jwt-secret-key-at-least-32-bytes-long",
      DEV_DUMMY_WA: "true",
      LOGIN_MAX_ATTEMPTS: "20",
    },
  },
});
