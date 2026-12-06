#!/usr/bin/env node
// Optional browser smoke test for the local UI.
//
// Uses Lightpanda for the rendered DOM, app.js boot, accessibility labels, and
// an htmx click-through of the save dialog and extraction flow. Run with
// `task ui-smoke`; it skips cleanly when Lightpanda is not installed.
import { readFile } from "node:fs/promises";
import { join } from "node:path";

import {
	commandExists,
	findFreePort,
	makeTempDir,
	removeTempDir,
	repoRoot,
	startApp,
	startLightpanda,
} from "./ui-harness.mjs";

const root = repoRoot();

function skip(message) {
	console.log(`skip: ${message}`);
	process.exit(0);
}

function assert(condition, message) {
	if (!condition) {
		throw new Error(message);
	}
}

async function connectCDP(baseURL) {
	const version = await (await fetch(`${baseURL}/json/version`)).json();
	const ws = new WebSocket(version.webSocketDebuggerUrl);

	await new Promise((resolve, reject) => {
		ws.addEventListener("open", resolve, { once: true });
		ws.addEventListener("error", reject, { once: true });
	});

	let nextID = 0;
	const pending = new Map();

	ws.addEventListener("message", (event) => {
		const message = JSON.parse(event.data);
		const handler = pending.get(message.id);
		if (!handler) {
			return;
		}
		pending.delete(message.id);
		if (message.error) {
			handler.reject(new Error(JSON.stringify(message.error)));
			return;
		}
		handler.resolve(message.result);
	});

	function send(method, params = {}, sessionId) {
		const id = ++nextID;
		const payload = { id, method, params };
		if (sessionId) {
			payload.sessionId = sessionId;
		}
		ws.send(JSON.stringify(payload));
		return new Promise((resolve, reject) => {
			pending.set(id, { resolve, reject });
		});
	}

	async function open(url) {
		const { targetId } = await send("Target.createTarget", { url });
		const { sessionId } = await send("Target.attachToTarget", {
			targetId,
			flatten: true,
		});

		async function evaluate(expression) {
			const result = await send(
				"Runtime.evaluate",
				{ expression, returnByValue: true, awaitPromise: true },
				sessionId,
			);
			if (result.exceptionDetails) {
				throw new Error(
					`page evaluation failed: ${result.exceptionDetails.text}`,
				);
			}
			return result.result && result.result.value;
		}

		async function waitFor(expression, label, timeout = 10000) {
			const deadline = Date.now() + timeout;
			while (Date.now() < deadline) {
				if (await evaluate(expression)) {
					return;
				}
				await new Promise((resolve) => setTimeout(resolve, 100));
			}
			throw new Error(`timed out waiting for ${label}`);
		}

		return { evaluate, waitFor };
	}

	return {
		open,
		close: () => ws.close(),
	};
}

if (!commandExists("lightpanda", ["fetch", "--help"])) {
	skip("lightpanda is not installed (https://lightpanda.io/).");
}
if (typeof WebSocket === "undefined") {
	skip("Node 22+ with a global WebSocket is required.");
}

const outDir = await makeTempDir("fgce-ui-smoke-");
let app;
let browser;
let cdp;

try {
	app = await startApp();
	const cdpPort = await findFreePort();
	browser = await startLightpanda({ port: cdpPort });
	cdp = await connectCDP(browser.url);

	const page = await cdp.open(app.url);
	await page.waitFor(
		"document.readyState === 'complete' && document.documentElement.classList.contains('fgce-js')",
		"page and app.js",
	);

	const htmxType = await page.evaluate("typeof htmx");
	assert(htmxType === "object" || htmxType === "function", "htmx did not load");

	const browseDisplay = await page.evaluate(
		"getComputedStyle(document.querySelector('[data-save-dialog]')).display",
	);
	assert(browseDisplay !== "none", "Browse control is hidden under JavaScript");

	const checkboxLabel = await page.evaluate(
		"document.querySelector('input[name=id]').labels[0].textContent.trim()",
	);
	assert(
		checkboxLabel === "Select Jugador Uno",
		`unexpected checkbox label: ${checkboxLabel}`,
	);

	const filenameLabel = await page.evaluate(
		"document.querySelector('[data-filename-input]').labels[0].textContent.replace(/\\s+/g, ' ').trim()",
	);
	assert(
		filenameLabel === "Filename for Jugador Uno",
		`unexpected filename label: ${filenameLabel}`,
	);

	// Lightpanda currently lacks Headers[Symbol.iterator], which htmx 4 uses
	// when reading response headers. This only patches the test browser.
	await page.evaluate(
		"if (!Headers.prototype[Symbol.iterator]) { Headers.prototype[Symbol.iterator] = function* () { yield* this.entries(); }; }",
	);

	await page.evaluate(
		`document.querySelector('input[name=out]').value = ${JSON.stringify(outDir)}`,
	);
	await page.evaluate("document.querySelector('[data-save-dialog]').click()");
	await page.waitFor(
		"document.getElementById('save-dialog').open && document.querySelector('[data-save-dialog-content]')",
		"save dialog",
	);

	const dialogTitle = await page.evaluate(
		"document.querySelector('#save-dialog-title').textContent",
	);
	assert(dialogTitle === "Save Jugador Uno", `unexpected dialog title: ${dialogTitle}`);

	const dialogDir = await page.evaluate(
		"document.querySelector('[data-save-dialog-content]').getAttribute('data-dir')",
	);
	assert(dialogDir === outDir, `save dialog directory = ${dialogDir}, want ${outDir}`);

	await page.evaluate(
		"document.querySelector('#save-dialog-filename').value = 'browser-smoke.xml'",
	);
	await page.evaluate("document.querySelector('[data-save-confirm]').click()");
	await page.waitFor("!document.getElementById('save-dialog').open", "dialog close");

	const rowFilename = await page.evaluate(
		"document.querySelector('[data-filename-input]').value",
	);
	const rowDir = await page.evaluate(
		"document.querySelector('[data-dir-input]').value",
	);
	assert(rowFilename === "browser-smoke.xml", `row filename = ${rowFilename}`);
	assert(rowDir === outDir, `row directory = ${rowDir}, want ${outDir}`);

	await page.evaluate(
		"[...document.querySelectorAll('button')].find((button) => button.textContent.trim() === 'Extract all').click()",
	);
	await page.waitFor(
		"document.querySelector('#extract-result').textContent.includes('Extracted 1 character')",
		"extraction result",
	);

	const expected = await readFile(
		join(root, "tests", "expected_character_id-00001_4.xml"),
	);
	const actual = await readFile(join(outDir, "browser-smoke.xml"));
	assert(actual.equals(expected), "extracted bytes differ from the CLI golden file");

	console.log("ui-smoke passed");
	console.log("  - app.js and htmx loaded; Browse control is visible");
	console.log("  - accessibility labels are present");
	console.log("  - save dialog opened and filled the row");
	console.log("  - htmx extraction wrote browser-smoke.xml with CLI-identical bytes");
} catch (error) {
	console.error(`ui-smoke failed: ${error.message}`);
	if (app) {
		console.error(`--- app log ---\n${app.logs()}`);
	}
	if (browser) {
		console.error(`--- lightpanda log ---\n${browser.logs()}`);
	}
	process.exitCode = 1;
} finally {
	cdp?.close();
	await browser?.stop();
	await app?.stop();
	await removeTempDir(outDir);
}
