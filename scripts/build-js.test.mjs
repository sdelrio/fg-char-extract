import assert from "node:assert/strict";
import { mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";

import { buildBundle, checkBundle } from "./build-js.mjs";

test("buildBundle is deterministic and minified", async () => {
	const first = await buildBundle();
	const second = await buildBundle();

	assert.equal(first, second, "two builds produced different bytes");
	assert.ok(first.length > 5_000, `bundle is suspiciously small: ${first.length} bytes`);
	assert.ok(!first.includes("window.FGCECharacterFilter"), "bundle still leaks a helper global");
	assert.ok(!first.includes("\n//"), "bundle kept source comments");
	assert.ok(first.split("\n").length <= 3, "bundle is not minified");
});

test("the committed bundle is current", async () => {
	assert.equal(
		await checkBundle(),
		true,
		"web/static/js/app.js is stale; run `task js-build`",
	);
});

test("checkBundle detects stale and fresh output", async () => {
	const dir = await mkdtemp(join(tmpdir(), "fgce-js-"));
	try {
		const outfile = join(dir, "app.js");
		await writeFile(outfile, "stale bundle");
		assert.equal(await checkBundle({ outfile }), false);

		await writeFile(outfile, await buildBundle());
		assert.equal(await checkBundle({ outfile }), true);
	} finally {
		await rm(dir, { recursive: true, force: true });
	}
});
