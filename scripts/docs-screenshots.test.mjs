// Deterministic checks for the optional docs screenshot capture.
//
// The Playwright capture itself stays out of the normal suite; these tests
// validate the plan and the committed PNGs so a refresh cannot land stale or
// oversized assets (issue #51).
import assert from "node:assert/strict";
import { readFile, stat } from "node:fs/promises";
import { join } from "node:path";
import { test } from "node:test";

import {
	SCREENSHOTS,
	SCREENSHOT_VIEWPORT,
	screenshotsDir,
} from "./docs-screenshots.mjs";
import { repoRoot } from "./ui-harness.mjs";

const root = repoRoot();
const dir = screenshotsDir(root);
const MAX_BYTES = 300 * 1024;

function pngSize(data) {
	assert.equal(
		data.subarray(0, 8).toString("hex"),
		"89504e470d0a1a0a",
		"expected a PNG signature",
	);
	return { width: data.readUInt32BE(16), height: data.readUInt32BE(20) };
}

test("screenshot plan covers the four documented UI states", () => {
	assert.deepEqual(
		SCREENSHOTS.map((shot) => shot.name),
		[
			"quickstart-library.png",
			"quickstart-save-dialog.png",
			"quickstart-campaign.png",
			"quickstart-loader.png",
		],
	);
	for (const shot of SCREENSHOTS) {
		assert.ok(shot.alt.trim().length > 0, `${shot.name} needs alt text`);
		assert.ok(shot.caption.trim().length > 0, `${shot.name} needs a caption`);
		assert.deepEqual(shot.viewport, SCREENSHOT_VIEWPORT);
	}
});

test("screenshots are written under the docs site image directory", () => {
	assert.equal(
		dir,
		join(root, "docs-site", "public", "images", "screenshots"),
	);
	for (const shot of SCREENSHOTS) {
		assert.ok(!shot.name.includes("dist/"), `${shot.name} must not use dist/`);
	}
});

test("committed screenshots are optimized 1440x900 PNGs", async () => {
	for (const shot of SCREENSHOTS) {
		const path = join(dir, shot.name);
		const info = await stat(path);
		assert.ok(
			info.size < MAX_BYTES,
			`${shot.name} is ${info.size} bytes, want under ${MAX_BYTES}`,
		);
		assert.deepEqual(pngSize(await readFile(path)), SCREENSHOT_VIEWPORT, shot.name);
	}
});
