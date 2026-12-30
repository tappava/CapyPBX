// @ts-check
const { defineConfig } = require('@playwright/test');

module.exports = defineConfig({
  testDir: './specs',
  timeout: 30_000,
  fullyParallel: false,
  workers: 1,
  reporter: [['list']],
  use: {
    baseURL: 'http://127.0.0.1:28080',
    viewport: { width: 1400, height: 900 },
    trace: 'off',
    // Optional: use an already installed Chromium instead of `npx playwright install chromium`.
    launchOptions: process.env.CHROMIUM_PATH ? { executablePath: process.env.CHROMIUM_PATH } : {},
  },
  webServer: {
    command: 'node server.mjs',
    url: 'http://127.0.0.1:28080/api/v1/health',
    timeout: 180_000,
    reuseExistingServer: false,
  },
});
