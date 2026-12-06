#!/usr/bin/env node
// Optional Playwright visual smoke test.
//
// Captures the library UI at the DESIGN.md review widths so a human can check
// layout and spacing. Run with `task ui-visual`; it skips cleanly when
// Playwright or its browser binaries are not installed.
import { spawnSync } from "node:child_process";
import { mkdir } from "node:fs/promises";
import { join } from "node:path";

import { commandExists, repoRoot, startApp } from "./ui-harness.mjs";

const root = repoRoot();
const screenshotDir = join(root, "dist", "ui-screenshots");
const viewports = [
	{ width: 360, height: 900 },
	{ width: 768, height: 1024 },
	{ width: 1024, height: 900 },
	{ width: 1440, height: 900 },
];

function findPlaywright() {
	if (commandExists("playwright", ["--version"])) {
		return ["playwright"];
	}
	const local = spawnSync("npx", ["--no-install", "playwright", "--version"], {
		stdio: "ignore",
	});
	if (!local.error && local.status === 0) {
		return ["npx", "--no-install", "playwright"];
	}
	return null;
}

function missingBrowser(output) {
	return /Executable doesn't exist|playwright install|browserType\.launch/i.test(
		output,
	);
}

const playwright = findPlaywright();
if (!playwright) {
	console.log("skip: Playwright is not installed.");
	console.log("Install it and the Chromium browser, then rerun:");
	console.log("  npm install -D @playwright/test");
	console.log("  npx playwright install chromium");
	process.exit(0);
}

await mkdir(screenshotDir, { recursive: true });

let app;
let skipped = false;
try {
	app = await startApp();

	for (const { width, height } of viewports) {
		const filename = join(screenshotDir, `library-${width}.png`);
		const result = spawnSync(
			playwright[0],
			[
				...playwright.slice(1),
				"screenshot",
				"--full-page",
				`--viewport-size=${width},${height}`,
				"--wait-for-selector=html.fgce-js",
				"--wait-for-timeout=250",
				app.url,
				filename,
			],
			{ cwd: root, encoding: "utf8" },
		);
		const output = `${result.stdout || ""}\n${result.stderr || ""}`;

		if (result.status !== 0) {
			if (missingBrowser(output)) {
				console.log("skip: Playwright browser binaries are not installed.");
				console.log("Run `npx playwright install chromium`, then rerun.");
				skipped = true;
				break;
			}
			throw new Error(
				`playwright screenshot failed for ${width}x${height}:\n${output.trim()}`,
			);
		}

		console.log(`wrote ${filename}`);
	}

	if (!skipped) {
		console.log(`ui-visual passed: review ${screenshotDir}`);
	}
} catch (error) {
	console.error(`ui-visual failed: ${error.message}`);
	if (app) {
		console.error(`--- app log ---\n${app.logs()}`);
	}
	process.exitCode = 1;
} finally {
	await app?.stop();
}
