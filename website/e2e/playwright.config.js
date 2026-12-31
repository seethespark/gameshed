'use strict';
const path = require('path');
const { defineConfig, devices } = require('@playwright/test');

const port = process.env.E2E_PORT || '8123';

module.exports = defineConfig({
  testDir: './tests',
  forbidOnly: !!process.env.CI,
  // One at a time: the account tests of both projects share a database and a port, so two at once
  // would answer each other's browsers and lose the links they email.
  workers: 1,
  use: { baseURL: `http://127.0.0.1:${port}`, trace: 'retain-on-failure' },
  projects: [
    { name: 'desktop', use: { ...devices['Desktop Chrome'] } },
    { name: 'phone', use: { ...devices['Pixel 7'] } },
  ],
  webServer: {
    command: `go run . -addr 127.0.0.1:${port}`,
    cwd: path.join(__dirname, '..'),
    url: `http://127.0.0.1:${port}/`,
    // An empty PORT makes the server read the games from disk, as `go run .` does.
    env: { PORT: '' },
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
