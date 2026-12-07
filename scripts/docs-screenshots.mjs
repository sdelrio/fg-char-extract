#!/usr/bin/env node
// Optional Playwright capture for the Quickstart UI screenshots.
//
// Reproduces docs-site/public/images/screenshots/*.png from testdata/db.xml so
// the committed assets are reviewable. Run with `task docs-screenshots`; it
// skips cleanly when Playwright or its browser binaries are absent and never
// runs in CI.
//
// Capture rules (issue #51):
//   - 1440x900 viewport, not a full-page capture.
//   - repo fixture only, so names and counts stay reproducible.
//   - no personal paths or header version in the images.
import { mkdir, rm } from "node:fs/promises";
import { join, relative } from "node:path";
import { pathToFileURL } from "node:url";

import { commandExists, repoRoot, startApp } from "./ui-harness.mjs";

export const SCREENSHOT_VIEWPORT = { width: 1440, height: 900 };

export const SCREENSHOTS = [
	{
		name: "quickstart-library.png",
		alt: "The Characters page showing the filter and sort toolbar, a character list with a Barbarian 4 badge, filename fields, the Jugador Uno preview with abilities and skills, and the Extract and Download actions.",
		caption:
			"After `--serve testdata/db.xml` the Characters page lets you filter, sort, and tick characters, edit filenames, preview a sheet, then extract or download.",
		viewport: SCREENSHOT_VIEWPORT,
	},
	{
		name: "quickstart-save-dialog.png",
		alt: "The save dialog centered over the dimmed character library, with directory links, an editable filename, and Cancel and Use this location actions.",
		caption:
			"The save dialog picks an existing output directory and filename for one character.",
		viewport: SCREENSHOT_VIEWPORT,
	},
	{
		name: "quickstart-campaign.png",
		alt: "The Campaign page showing the loaded db.xml path, one character, a replacement note, and the Load another… action.",
		caption:
			"The Campaign page shows the loaded path and roster size; Load another… replaces the campaign without a restart.",
		viewport: SCREENSHOT_VIEWPORT,
	},
	{
		name: "quickstart-loader.png",
		alt: "The Campaign page loader with a campaign path field, a Load button, and a Browse button.",
		caption:
			"Starting without a file opens the Campaign page loader, where you can type a server-side path or browse for db.xml.",
		viewport: SCREENSHOT_VIEWPORT,
	},
];

// Neutral illustrative output path shown in the library screenshot. The save
// dialog needs a real directory, so its absolute path is hidden and the field
// is restored to this value before capturing.
const NEUTRAL_OUTPUT = "character-exports";
// The server resolves startup paths to absolute paths. Show the fixture as it
// was passed to `--serve` on the Campaign page so the image never exposes a
// checkout location.
const FIXTURE_PATH = "testdata/db.xml";

export function screenshotsDir(root = repoRoot()) {
	return join(root, "docs-site", "public", "images", "screenshots");
}

async function loadPlaywright() {
	for (const specifier of ["playwright", "@playwright/test"]) {
		try {
			const module = await import(specifier);
			if (module.chromium) {
				return module;
			}
		} catch {
			// Try the next package name.
		}
	}
	return null;
}

function missingBrowser(output) {
	return /Executable doesn't exist|playwright install|browserType\.launch/i.test(
		output,
	);
}

function skip(message) {
	console.log(`skip: ${message}`);
	console.log("Install it and the Chromium browser, then rerun:");
	console.log("  npm install -D @playwright/test");
	console.log("  npx playwright install chromium");
}

// hideChrome removes capture-only chrome: the header version would otherwise
// go stale at each release, and the dialog's current-directory line would leak
// a local path. The app sets `style-src 'self'`, so remove nodes instead of
// injecting styles.
async function hideChrome(page, { hideDialogPath = false } = {}) {
	await page.evaluate((hideDialog) => {
		document.querySelector(".fgce-version")?.remove();
		if (!hideDialog) {
			return;
		}
		const dialog = document.getElementById("save-dialog");
		for (const helper of dialog?.querySelectorAll(
			".fgce-dialog-body > p.fgce-helper",
		) ?? []) {
			helper.remove();
		}
	}, hideDialogPath);
}

async function screenshot(page, dir, name) {
	const path = join(dir, name);
	await page.screenshot({ path, animations: "disabled", caret: "hide" });
	console.log(`wrote ${relative(repoRoot(), path)}`);
}

async function capture(browser, dir, scratchDir) {
	let app;
	let loaderApp;
	try {
		app = await startApp();
		const page = await browser.newPage({ viewport: SCREENSHOT_VIEWPORT });
		await page.goto(app.url);
		await page.waitForSelector("html.fgce-js");
		await page.waitForSelector(".fgce-character-list .fgce-character-row");

		// Preview the first character and tick its row so the screenshot shows
		// the selected state and the preview actions.
		await page.locator(".fgce-character-link").first().click();
		await page.waitForSelector("#detail #detail-title");
		await page.locator('input[name="id"]').first().check();
		await page.locator("#output-dir").fill(NEUTRAL_OUTPUT);
		await hideChrome(page);
		await screenshot(page, dir, "quickstart-library.png");

		// The dialog needs an existing directory with subdirectories to show a
		// directory list. Its absolute path is hidden before the capture.
		await page.locator("#output-dir").fill(scratchDir);
		await page.locator("[data-save-dialog]").first().click();
		await page.waitForSelector("#save-dialog[open] [data-save-dialog-content]");
		await hideChrome(page, { hideDialogPath: true });
		await page.evaluate((value) => {
			document.getElementById("output-dir").value = value;
		}, NEUTRAL_OUTPUT);
		await screenshot(page, dir, "quickstart-save-dialog.png");

		// Campaign page: rewrite the resolved path to the fixture argument so the
		// image never exposes a checkout location.
		await page.goto(`${app.url}campaign`);
		await page.waitForSelector(".fgce-campaign");
		await page.evaluate((fixture) => {
			const path = document.querySelector(".fgce-campaign .fgce-status dd code");
			if (path) {
				path.textContent = fixture;
			}
		}, FIXTURE_PATH);
		await hideChrome(page);
		await screenshot(page, dir, "quickstart-campaign.png");
		await page.close();

		loaderApp = await startApp({ fixture: null });
		const loaderPage = await browser.newPage({ viewport: SCREENSHOT_VIEWPORT });
		await loaderPage.goto(loaderApp.url);
		await loaderPage.waitForSelector("html.fgce-js");
		await loaderPage.waitForSelector("#campaign-path");
		await hideChrome(loaderPage);
		await screenshot(loaderPage, dir, "quickstart-loader.png");
		await loaderPage.close();
	} finally {
		await app?.stop();
		await loaderApp?.stop();
	}
}

async function main() {
	if (!commandExists("npx", ["--no-install", "playwright", "--version"])) {
		skip("Playwright is not installed.");
		return;
	}

	const playwright = await loadPlaywright();
	if (!playwright) {
		skip("The Playwright module is not resolvable.");
		return;
	}

	const root = repoRoot();
	const dir = screenshotsDir(root);
	const scratchDir = join(root, "dist", "docs-screens", "character-exports");
	await mkdir(dir, { recursive: true });
	await rm(scratchDir, { recursive: true, force: true });
	await mkdir(join(scratchDir, "characters"), { recursive: true });
	await mkdir(join(scratchDir, "backups"), { recursive: true });

	let browser;
	try {
		browser = await playwright.chromium.launch();
	} catch (error) {
		if (missingBrowser(error.message)) {
			skip("Playwright browser binaries are not installed.");
			await rm(scratchDir, { recursive: true, force: true });
			return;
		}
		throw error;
	}

	try {
		await capture(browser, dir, scratchDir);
		console.log(`docs-screenshots passed: review ${relative(root, dir)}`);
	} finally {
		await browser.close();
		await rm(scratchDir, { recursive: true, force: true });
	}
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
	try {
		await main();
	} catch (error) {
		console.error(`docs-screenshots failed: ${error.message}`);
		process.exitCode = 1;
	}
}
