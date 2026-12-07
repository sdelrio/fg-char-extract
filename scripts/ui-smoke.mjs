#!/usr/bin/env node
// Optional browser smoke test for the local UI.
//
// Uses Lightpanda for the rendered DOM, app.js boot, accessibility labels, and
// an htmx click-through of the output picker, bulk rename, save dialog, and
// extraction flow, then real Chrome (when installed) for native form POSTs.
// Run with `task ui-smoke`; it skips cleanly when Lightpanda is not installed.
import { mkdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";

import {
	commandExists,
	connectCDP,
	findChrome,
	findFreePort,
	makeTempDir,
	removeTempDir,
	repoRoot,
	startApp,
	startChrome,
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

// checkChromeNativeForms drives real Chrome through CDP to regression-test
// native form POSTs. Lightpanda does not reproduce Chrome's referrer-policy
// handling, where a no-referrer document sends Origin: null. See issue #30.
async function checkChromeNativeForms() {
	let loaderApp;
	let chrome;
	let cdp;
	try {
		loaderApp = await startApp({ fixture: null });
		chrome = await startChrome({ port: await findFreePort() });
		cdp = await connectCDP(chrome.url);

		const page = await cdp.open(loaderApp.url);
		await page.waitFor("document.readyState === 'complete'", "loader page");
		await page.evaluate(
			`document.querySelector('#campaign-path').value = ${JSON.stringify(join(root, "testdata", "db.xml"))}`,
		);
		await page.evaluate(
			`document.querySelector('form[action="/campaign"] button[type="submit"]').click()`,
		);
		await page.waitFor(
			`location.pathname === '/' && document.body.textContent.includes('Jugador Uno')`,
			"library after the native Load submit",
		);
		assert(
			!(await page.evaluate(
				"document.body.textContent.includes('Cross-origin')",
			)),
			"native campaign form POST was rejected as cross-origin",
		);

		await page.send("Network.enable");
		const download = new Promise((resolve) => {
			const off = cdp.on("Network.responseReceived", ({ response }) => {
				if (response.url.endsWith("/download")) {
					off();
					resolve(response);
				}
			});
		});
		await page.evaluate("document.querySelector('input[name=id]').checked = true");
		await page.evaluate(
			`document.querySelector('button[formaction="/download"]').click()`,
		);
		const response = await Promise.race([
			download,
			new Promise((_, reject) => {
				setTimeout(
					() => reject(new Error("timed out waiting for /download")),
					10000,
				);
			}),
		]);
		assert(
			response.status === 200,
			`/download native form POST returned ${response.status}`,
		);

		console.log("  - Chrome native form POSTs: Load and Download ZIP succeeded");
	} finally {
		cdp?.close();
		await chrome?.stop();
		await loaderApp?.stop();
	}
}

// checkRosterSort exercises the client-side roster sort with a multi-character
// fixture, including selection and active-filter preservation.
async function checkRosterSort() {
	const fixtureDir = await makeTempDir("fgce-sort-fixture-");
	const fixture = join(fixtureDir, "db.xml");
	await writeFile(
		fixture,
		`<?xml version="1.0"?><root version="3.1" release="7|CoreRPG:3"><charsheet>
			<id-1><name>Zed</name><level>2</level></id-1>
			<id-2><name>Alice</name><level>10</level></id-2>
			<id-3><name>Bob</name><level>3</level></id-3>
		</charsheet></root>`,
	);
	let app;
	let browser;
	let cdp;
	try {
		app = await startApp({ fixture });
		browser = await startLightpanda({ port: await findFreePort() });
		cdp = await connectCDP(browser.url);
		const page = await cdp.open(app.url);
		await page.waitFor(
			"document.readyState === 'complete' && document.documentElement.classList.contains('fgce-js')",
			"sort page and app.js",
		);

		const initialNames = await page.evaluate(
			"[...document.querySelectorAll('[data-character-row] .fgce-character-name')].map((el) => el.textContent)",
		);
		assert(
			initialNames.join(",") === "Zed,Alice,Bob",
			`unexpected document order: ${initialNames.join(",")}`,
		);
		const sortDisabled = await page.evaluate(
			"document.querySelector('#character-sort').disabled",
		);
		assert(!sortDisabled, "sort control is disabled for a three-row roster");
		const filterLabel = await page.evaluate(
			"document.querySelector('#character-filter').labels[0].textContent.trim()",
		);
		assert(
			filterLabel === "Filter characters",
			`unexpected filter label: ${filterLabel}`,
		);

		await page.evaluate(
			"(() => { const box = document.querySelector('input[name=id][value=id-2]'); box.checked = true; box.dispatchEvent(new Event('change', { bubbles: true })); })()",
		);
		await page.waitFor(
			"document.querySelector('[data-character-status]').textContent === '1 selected · 3 shown of 3'",
			"multi-row selection status",
		);

		await page.evaluate(
			"(() => { const input = document.querySelector('#character-filter'); input.value = 'o'; input.dispatchEvent(new Event('input', { bubbles: true })); })()",
		);
		await page.waitFor(
			"document.querySelector('[data-character-status]').textContent === '1 selected · 1 shown of 3'",
			"multi-row filtered status",
		);

		await page.evaluate(
			"(() => { const select = document.querySelector('#character-sort'); select.value = 'name'; select.dispatchEvent(new Event('change', { bubbles: true })); })()",
		);
		await page.waitFor(
			"document.querySelector('[data-character-row] .fgce-character-name').textContent === 'Alice'",
			"name-sorted roster",
		);
		const sortedNames = await page.evaluate(
			"[...document.querySelectorAll('[data-character-row] .fgce-character-name')].map((el) => el.textContent)",
		);
		assert(
			sortedNames.join(",") === "Alice,Bob,Zed",
			`unexpected name sort: ${sortedNames.join(",")}`,
		);
		const preserved = await page.evaluate(
			"document.querySelector('input[name=id][value=id-2]').checked && document.querySelector('#character-filter').value === 'o' && document.querySelector('[data-character-row=\"id-2\"]').hidden && !document.querySelector('[data-character-row=\"id-3\"]').hidden",
		);
		assert(preserved, "sorting lost the selection or the active filter");

		await page.evaluate(
			"(() => { const select = document.querySelector('#character-sort'); select.value = 'level-asc'; select.dispatchEvent(new Event('change', { bubbles: true })); })()",
		);
		await page.waitFor(
			"document.querySelector('[data-character-row] .fgce-character-name').textContent === 'Zed'",
			"level-sorted roster",
		);

		await page.evaluate(
			"(() => { const select = document.querySelector('#character-sort'); select.value = 'document'; select.dispatchEvent(new Event('change', { bubbles: true })); })()",
		);
		await page.waitFor(
			"document.querySelector('[data-character-row] .fgce-character-name').textContent === 'Zed'",
			"restored document order",
		);

		await page.evaluate("document.querySelector('[data-clear-filter]').click()");
		await page.waitFor(
			"document.querySelector('[data-character-status]').textContent === '1 selected · 3 shown of 3' && document.querySelector('input[name=id][value=id-2]').checked",
			"clear filter after sorting",
		);
		console.log("  - sort reordered the roster and preserved selection plus filter state");
	} finally {
		cdp?.close();
		await browser?.stop();
		await app?.stop();
		await removeTempDir(fixtureDir);
	}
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

	const toolbarHidden = await page.evaluate(
		"document.querySelector('[data-character-toolbar]') === null && document.querySelector('[data-character-empty]') === null",
	);
	assert(
		toolbarHidden,
		"single-character roster still renders the filter/sort toolbar",
	);
	console.log("  - single-character roster hides the filter/sort toolbar");

	// Lightpanda currently lacks Headers[Symbol.iterator], which htmx 4 uses
	// when reading response headers. This only patches the test browser.
	await page.evaluate(
		"if (!Headers.prototype[Symbol.iterator]) { Headers.prototype[Symbol.iterator] = function* () { yield* this.entries(); }; }",
	);

	await page.evaluate(
		`document.querySelector('input[name=out]').value = ${JSON.stringify(outDir)}`,
	);

	// The global output-directory picker must only fill the text field; it must
	// never submit the extraction form.
	await page.evaluate(`(() => {
		window.__fgceExtractRequests = 0;
		document.body.addEventListener('htmx:beforeRequest', (event) => {
			const ctx = event.detail && event.detail.ctx;
			const action = ctx && ctx.request && ctx.request.action;
			if (action && action.includes('/extract')) {
				window.__fgceExtractRequests += 1;
			}
		});
	})()`);
	const chosenDir = join(outDir, "chosen");
	await mkdir(chosenDir);
	await page.evaluate("document.querySelector('[data-output-dialog]').click()");
	await page.waitFor(
		"document.getElementById('output-dialog').open && document.querySelector('[data-output-dialog-content]')",
		"output dialog",
	);
	const outputTitle = await page.evaluate(
		"document.querySelector('#output-dialog-title').textContent",
	);
	assert(
		outputTitle === "Choose output directory",
		`unexpected output dialog title: ${outputTitle}`,
	);
	const outputDir = await page.evaluate(
		"document.querySelector('[data-output-dialog-content]').getAttribute('data-dir')",
	);
	assert(outputDir === outDir, `output dialog directory = ${outputDir}, want ${outDir}`);
	const chosenRowWired = await page.evaluate(`(() => {
		const link = [...document.querySelectorAll('#output-dialog a')].find(
			(anchor) => anchor.textContent.trim() === 'chosen/',
		);
		return !!link && link.getAttribute('hx-target') === '#output-dialog';
	})()`);
	assert(chosenRowWired, "output dialog did not render a wired subdirectory row");

	// Simulate a stale text field: confirming must copy the dialog's directory
	// back into it rather than leaving the old value.
	await page.evaluate(`document.getElementById('output-dir').value = ''`);
	await page.evaluate(`document.getElementById('output-dir').addEventListener('focus', () => {
		window.__fgceOutputFocused = true;
	})`);
	await page.evaluate("document.querySelector('[data-output-confirm]').click()");
	await page.waitFor("!document.getElementById('output-dialog').open", "output dialog close");

	const pickedDir = await page.evaluate(
		"document.getElementById('output-dir').value",
	);
	assert(pickedDir === outputDir, `output directory = ${pickedDir}, want ${outputDir}`);
	const extractRequests = await page.evaluate("window.__fgceExtractRequests");
	assert(extractRequests === 0, "output dialog submitted the extraction form");
	const outputFocus = await page.evaluate(
		"(() => { const active = document.activeElement; return active ? (active.id || active.tagName) : 'none'; })()",
	);
	const outputFocused = await page.evaluate("window.__fgceOutputFocused === true");
	assert(
		outputFocused,
		`output dialog did not return focus to the output field (focused ${outputFocus})`,
	);
	console.log("  - output dialog confirmed a directory without extracting");

	await page.evaluate(
		`document.getElementById('output-dir').value = ${JSON.stringify(outDir)}`,
	);

	// Bulk rename must apply a pattern to the selected row without extracting.
	const bulkDisplay = await page.evaluate(
		"getComputedStyle(document.querySelector('[data-bulk-rename]')).display",
	);
	assert(bulkDisplay !== "none", "Bulk rename control is hidden under JavaScript");
	const applyDisabled = await page.evaluate(
		"document.querySelector('[data-bulk-apply]').disabled",
	);
	assert(applyDisabled, "Bulk rename Apply is enabled with no selection");

	await page.evaluate(`(() => {
		const box = document.querySelector('input[name=id]');
		box.checked = true;
		box.dispatchEvent(new Event('change', { bubbles: true }));
	})()`);
	const bulkEnabled = await page.evaluate(
		"!document.querySelector('[data-bulk-rename]').disabled",
	);
	assert(bulkEnabled, "Bulk rename stayed disabled after selecting a row");
	await page.evaluate("document.querySelector('[data-bulk-rename]').click()");
	await page.waitFor(
		"document.getElementById('bulk-rename-dialog').open && document.querySelector('[data-bulk-rename-content]')",
		"bulk rename dialog",
	);
	const bulkTitle = await page.evaluate(
		"document.querySelector('#bulk-rename-title').textContent",
	);
	assert(
		bulkTitle === "Rename selected characters",
		`unexpected bulk rename title: ${bulkTitle}`,
	);
	const bulkScope = await page.evaluate(
		"document.querySelector('[data-bulk-scope]').textContent",
	);
	assert(
		bulkScope === "Applies to 1 selected character",
		`unexpected bulk rename scope: ${bulkScope}`,
	);
	const bulkDefault = await page.evaluate(
		"document.querySelector('[data-bulk-pattern]').value",
	);
	assert(
		bulkDefault === "{campaign}_{id}_{level}",
		`unexpected default pattern: ${bulkDefault}`,
	);

	await page.evaluate(`(() => {
		const input = document.querySelector('[data-bulk-pattern]');
		input.value = '{name}_{level}';
		input.dispatchEvent(new Event('input', { bubbles: true }));
	})()`);
	await page.waitFor(
		"document.querySelector('[data-bulk-preview]').textContent.includes('Jugador Uno_4.xml')",
		"bulk rename preview",
	);
	const applyEnabled = await page.evaluate(
		"!document.querySelector('[data-bulk-apply]').disabled",
	);
	assert(applyEnabled, "Bulk rename Apply stayed disabled for a valid pattern");

	await page.evaluate("document.querySelector('[data-bulk-apply]').click()");
	await page.waitFor(
		"location.pathname === '/filenames' && document.getElementById('file-id-00001').value === 'Jugador Uno_4.xml'",
		"renamed filename",
	);
	const renamedChecked = await page.evaluate(
		"document.querySelector('input[name=id]').checked",
	);
	assert(renamedChecked, "bulk rename cleared the row selection");
	const extractedAfterRename = await page.evaluate(
		"document.body.textContent.includes('Extracted 1 character')",
	);
	assert(!extractedAfterRename, "bulk rename extracted characters");
	console.log("  - bulk rename applied a pattern without extracting");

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
		join(root, "testdata", "expected_character_id-00001_4.xml"),
	);
	const actual = await readFile(join(outDir, "browser-smoke.xml"));
	assert(actual.equals(expected), "extracted bytes differ from the CLI golden file");

	if (findChrome()) {
		await checkChromeNativeForms();
	} else {
		console.log("  - skipped Chrome native-form check: Chrome is not installed");
	}

	await checkRosterSort();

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
