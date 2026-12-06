// Shared helpers for the optional browser smoke tests.
import { spawn, spawnSync } from "node:child_process";
import { access, mkdtemp, rm } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const root = dirname(dirname(fileURLToPath(import.meta.url)));

export function repoRoot() {
	return root;
}

export function commandExists(command, args = ["--version"]) {
	const result = spawnSync(command, args, { stdio: "ignore" });
	return !result.error;
}

export function sleep(ms) {
	return new Promise((resolve) => setTimeout(resolve, ms));
}

export async function findFreePort() {
	return new Promise((resolve, reject) => {
		const server = createServer();
		server.unref();
		server.on("error", reject);
		server.listen(0, "127.0.0.1", () => {
			const { port } = server.address();
			server.close(() => resolve(port));
		});
	});
}

export async function waitForHTTP(url, timeout = 15000) {
	const deadline = Date.now() + timeout;
	let lastError = "no response";
	while (Date.now() < deadline) {
		try {
			const response = await fetch(url);
			if (response.ok) {
				return response;
			}
			lastError = `HTTP ${response.status}`;
		} catch (error) {
			lastError = error.message;
		}
		await sleep(100);
	}
	throw new Error(`timed out waiting for ${url}: ${lastError}`);
}

export function stopChild(child) {
	if (!child || child.exitCode !== null) {
		return Promise.resolve();
	}
	return new Promise((resolve) => {
		const timer = setTimeout(() => {
			child.kill("SIGKILL");
			resolve();
		}, 2000);
		timer.unref();
		child.once("exit", () => {
			clearTimeout(timer);
			resolve();
		});
		child.kill("SIGTERM");
	});
}

function captureLogs(child) {
	const chunks = [];
	child.stdout?.on("data", (chunk) => chunks.push(chunk.toString()));
	child.stderr?.on("data", (chunk) => chunks.push(chunk.toString()));
	return () => chunks.join("");
}

export async function startApp({ fixture = "tests/db.xml" } = {}) {
	const binary = join(root, "dist", "fg-char-extract");
	try {
		await access(binary);
	} catch {
		throw new Error("dist/fg-char-extract is missing; run `task build` first.");
	}

	const port = await findFreePort();
	const child = spawn(
		binary,
		["--serve", "--addr", `127.0.0.1:${port}`, fixture],
		{ cwd: root, stdio: ["ignore", "pipe", "pipe"] },
	);
	const logs = captureLogs(child);
	const url = `http://127.0.0.1:${port}/`;

	try {
		await waitForHTTP(url);
	} catch (error) {
		child.kill("SIGTERM");
		throw new Error(`${error.message}\n${logs()}`);
	}

	return {
		url,
		port,
		child,
		logs,
		stop: () => stopChild(child),
	};
}

export async function startLightpanda({ port }) {
	const child = spawn(
		"lightpanda",
		["serve", "--host", "127.0.0.1", "--port", String(port)],
		{ stdio: ["ignore", "pipe", "pipe"] },
	);
	const logs = captureLogs(child);
	const url = `http://127.0.0.1:${port}`;

	try {
		await waitForHTTP(`${url}/json/version`);
	} catch (error) {
		child.kill("SIGTERM");
		throw new Error(`${error.message}\n${logs()}`);
	}

	return {
		url,
		child,
		logs,
		stop: () => stopChild(child),
	};
}

export async function makeTempDir(prefix = "fgce-ui-") {
	return mkdtemp(join(tmpdir(), prefix));
}

export async function removeTempDir(dir) {
	await rm(dir, { recursive: true, force: true });
}
