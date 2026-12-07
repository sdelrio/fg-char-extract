#!/usr/bin/env node
// Bundle web/src/js into the committed web/static/js/app.js with esbuild.
// Run `task js-build` after editing sources; `task js-check` fails when the
// committed bundle is stale. Release builds need only the committed file.
import { readFile, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

import { build } from "esbuild";

const scriptDir = dirname(fileURLToPath(import.meta.url));
const root = dirname(scriptDir);
const entry = join(root, "web", "src", "js", "app.js");
const outfile = join(root, "web", "static", "js", "app.js");

// buildBundle returns the deterministic, minified IIFE without touching disk.
export async function buildBundle() {
	const result = await build({
		entryPoints: [entry],
		outfile,
		bundle: true,
		write: false,
		minify: true,
		format: "iife",
		target: ["es2020"],
		legalComments: "none",
		charset: "utf8",
		logLevel: "silent",
	});
	const output = result.outputFiles && result.outputFiles[0];
	if (!output) {
		throw new Error("esbuild produced no output");
	}
	return output.text;
}

// checkBundle reports whether target is byte-identical to a fresh build.
export async function checkBundle({ outfile: target = outfile } = {}) {
	let current;
	try {
		current = await readFile(target, "utf8");
	} catch {
		return false;
	}
	return current === await buildBundle();
}

async function main() {
	if (process.argv.includes("--check")) {
		if (await checkBundle()) {
			console.log("js-check passed: web/static/js/app.js is current");
			return;
		}
		console.error(
			"web/static/js/app.js is stale or missing; run `task js-build`.",
		);
		process.exitCode = 1;
		return;
	}

	const bundle = await buildBundle();
	await writeFile(outfile, bundle);
	console.log(
		`wrote web/static/js/app.js (${Buffer.byteLength(bundle)} bytes)`,
	);
}

if (resolve(process.argv[1] ?? "") === fileURLToPath(import.meta.url)) {
	main().catch((error) => {
		console.error(`build-js failed: ${error.message}`);
		process.exitCode = 1;
	});
}
