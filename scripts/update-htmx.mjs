#!/usr/bin/env node
// Refresh the vendored htmx copy and its version references.
//
// Usage:
//   node scripts/update-htmx.mjs --level patch
//   node scripts/update-htmx.mjs --level minor
//   node scripts/update-htmx.mjs --level major
//   node scripts/update-htmx.mjs --version 4.0.2

import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const jsDir = path.join(repoRoot, "web", "static", "js");
const versionPath = path.join(jsDir, "HTMX_VERSION");
const licensePath = path.join(jsDir, "HTMX-LICENSE.txt");
const bundlePath = path.join(jsDir, "htmx.min.js");
const registryURL = "https://registry.npmjs.org/htmx.org";
const docs = ["SPEC.md", "DESIGN.md", "AGENTS.md", "README.md"];
const levels = new Set(["patch", "minor", "major"]);

function usage() {
	console.log(`Usage: node scripts/update-htmx.mjs [--level patch|minor|major] [--version x.y.z]

  --level patch   latest patch in the current major.minor (default)
  --level minor   latest minor in the current major
  --level major   latest published major version
  --version       update to one exact published version`);
}

function parseVersion(raw) {
	const match = /^(\d+)\.(\d+)\.(\d+)$/.exec(raw.trim());
	if (!match) {
		return null;
	}
	return {
		raw: raw.trim(),
		major: Number(match[1]),
		minor: Number(match[2]),
		patch: Number(match[3]),
	};
}

function formatVersion(version) {
	return `${version.major}.${version.minor}.${version.patch}`;
}

function compareVersions(a, b) {
	return a.major - b.major || a.minor - b.minor || a.patch - b.patch;
}

function readCurrentVersion() {
	if (fs.existsSync(versionPath)) {
		return fs.readFileSync(versionPath, "utf8").trim();
	}

	const license = fs.readFileSync(licensePath, "utf8");
	const match = /^htmx (\d+\.\d+\.\d+)$/m.exec(license);
	if (!match) {
		throw new Error(`cannot determine the current htmx version from ${versionPath}`);
	}
	return match[1];
}

function selectLatest(versions, current, level) {
	const candidates = versions.filter((version) => {
		if (level === "patch") {
			return version.major === current.major && version.minor === current.minor;
		}
		if (level === "minor") {
			return version.major === current.major;
		}
		return true;
	});
	if (candidates.length === 0) {
		throw new Error(`no published htmx ${level} release found`);
	}

	candidates.sort(compareVersions);
	return candidates[candidates.length - 1];
}

async function fetchRegistry() {
	const response = await fetch(registryURL, {
		headers: { accept: "application/json" },
		signal: AbortSignal.timeout(30_000),
	});
	if (!response.ok) {
		throw new Error(`npm registry returned ${response.status} ${response.statusText}`);
	}
	return response.json();
}

async function downloadVendoredFiles(meta, version) {
	const info = meta.versions[version];
	if (!info) {
		throw new Error(`htmx ${version} is not published`);
	}

	const tarball =
		info.dist?.tarball ||
		`https://registry.npmjs.org/htmx.org/-/htmx.org-${version}.tgz`;
	const response = await fetch(tarball);
	if (!response.ok) {
		throw new Error(`downloading ${tarball} returned ${response.status}`);
	}

	const tempDir = fs.mkdtempSync(path.join(os.tmpdir(), "fgce-htmx-"));
	try {
		const archive = path.join(tempDir, "htmx.tgz");
		fs.writeFileSync(archive, Buffer.from(await response.arrayBuffer()));
		execFileSync(
			"tar",
			[
				"-xzf",
				archive,
				"-C",
				tempDir,
				"package/dist/htmx.min.js",
				"package/LICENSE",
			],
			{ stdio: "inherit" },
		);

		const bundle = fs.readFileSync(path.join(tempDir, "package/dist/htmx.min.js"), "utf8");
		const license = fs.readFileSync(path.join(tempDir, "package/LICENSE"), "utf8");
		if (bundle.trim() === "" || license.trim() === "") {
			throw new Error(`htmx ${version} tarball is missing dist/htmx.min.js or LICENSE`);
		}
		return { bundle, license };
	} finally {
		fs.rmSync(tempDir, { recursive: true, force: true });
	}
}

function writeVendoredFiles(version, files) {
	fs.mkdirSync(jsDir, { recursive: true });
	fs.writeFileSync(bundlePath, files.bundle);
	fs.writeFileSync(
		licensePath,
		`htmx ${version}\nhttps://github.com/bigskysoftware/htmx\n\n${files.license.trimEnd()}\n`,
	);
	fs.writeFileSync(versionPath, `${version}\n`);
}

function updateVersionReferences(current, next) {
	const changed = [];
	for (const file of docs) {
		const filename = path.join(repoRoot, file);
		if (!fs.existsSync(filename)) {
			continue;
		}
		const content = fs.readFileSync(filename, "utf8");
		const updated = content.replaceAll(current, next);
		if (updated !== content) {
			fs.writeFileSync(filename, updated);
			changed.push(file);
		}
	}
	return changed;
}

async function main() {
	const args = process.argv.slice(2);
	let level = "patch";
	let requestedVersion = "";
	let dryRun = false;

	for (let i = 0; i < args.length; i++) {
		switch (args[i]) {
			case "--level": {
				const value = args[++i];
				if (!value || value.startsWith("--")) {
					throw new Error("--level requires patch, minor, or major");
				}
				level = value;
				break;
			}
			case "--version": {
				const value = args[++i];
				if (!value || value.startsWith("--")) {
					throw new Error("--version requires x.y.z");
				}
				requestedVersion = value;
				break;
			}
			case "--dry-run":
				dryRun = true;
				break;
			case "--help":
			case "-h":
				usage();
				return;
			default:
				throw new Error(`unknown argument ${args[i]}`);
		}
	}

	if (!levels.has(level)) {
		throw new Error(`--level must be patch, minor, or major (got ${level})`);
	}
	if (requestedVersion !== "" && !parseVersion(requestedVersion)) {
		throw new Error(`--version must look like x.y.z (got ${requestedVersion})`);
	}

	const currentRaw = readCurrentVersion();
	const current = parseVersion(currentRaw);
	if (!current) {
		throw new Error(`current htmx version is not semver: ${currentRaw}`);
	}

	const meta = await fetchRegistry();
	let next;
	if (requestedVersion !== "") {
		if (!meta.versions[requestedVersion]) {
			throw new Error(`htmx ${requestedVersion} is not published`);
		}
		next = requestedVersion;
	} else {
		next = formatVersion(
			selectLatest(
				Object.keys(meta.versions).map(parseVersion).filter(Boolean),
				current,
				level,
			),
		);
	}

	if (next === currentRaw) {
		console.log(`htmx is already at ${currentRaw} (latest ${level})`);
		return;
	}
	if (dryRun) {
		console.log(`htmx ${currentRaw} -> ${next} (dry run)`);
		return;
	}

	const files = await downloadVendoredFiles(meta, next);
	writeVendoredFiles(next, files);
	const changed = updateVersionReferences(currentRaw, next);

	console.log(`htmx ${currentRaw} -> ${next}`);
	console.log(`Updated ${path.relative(repoRoot, bundlePath)} and ${path.relative(repoRoot, licensePath)}`);
	if (changed.length > 0) {
		console.log(`Updated version references in ${changed.join(", ")}`);
	}
	console.log("Run task test and task docs-build before committing.");
}

main().catch((error) => {
	console.error(`update-htmx: ${error.message}`);
	process.exit(1);
});
