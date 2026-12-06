// Shared helpers for the optional browser smoke tests.
import { spawn, spawnSync } from "node:child_process";
import { accessSync } from "node:fs";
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

export async function startApp({ fixture = "testdata/db.xml" } = {}) {
	const binary = join(root, "dist", "fg-char-extract");
	try {
		await access(binary);
	} catch {
		throw new Error("dist/fg-char-extract is missing; run `task build` first.");
	}

	const port = await findFreePort();
	const args = ["--serve", "--addr", `127.0.0.1:${port}`];
	if (fixture) {
		args.push(fixture);
	}
	const child = spawn(binary, args, {
		cwd: root,
		stdio: ["ignore", "pipe", "pipe"],
	});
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

// findChrome returns a Chrome/Chromium executable for the real-browser
// native-form checks, or null when none is installed.
export function findChrome() {
	const candidates = [
		process.env.CHROME_PATH,
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/usr/bin/google-chrome",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
	].filter(Boolean);

	for (const candidate of candidates) {
		try {
			accessSync(candidate);
			return candidate;
		} catch {
			// Try the next candidate.
		}
	}
	for (const command of ["google-chrome", "chromium", "chromium-browser"]) {
		if (commandExists(command)) {
			return command;
		}
	}
	return null;
}

export async function startChrome({ port }) {
	const chrome = findChrome();
	if (!chrome) {
		throw new Error("Chrome or Chromium is not installed.");
	}

	const profile = await makeTempDir("fgce-chrome-");
	const child = spawn(
		chrome,
		[
			"--headless=new",
			"--disable-gpu",
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-background-networking",
			"--disable-extensions",
			`--user-data-dir=${profile}`,
			`--remote-debugging-port=${port}`,
			"about:blank",
		],
		{ stdio: ["ignore", "pipe", "pipe"] },
	);
	const logs = captureLogs(child);
	const url = `http://127.0.0.1:${port}`;

	try {
		await waitForHTTP(`${url}/json/version`);
	} catch (error) {
		child.kill("SIGTERM");
		await removeTempDir(profile);
		throw new Error(`${error.message}\n${logs()}`);
	}

	return {
		url,
		child,
		logs,
		stop: async () => {
			await stopChild(child);
			await removeTempDir(profile);
		},
	};
}

// connectCDP returns a minimal Chrome DevTools Protocol client. open() creates
// a target, attaches a flattened session, and exposes evaluate, waitFor, and
// session-scoped send helpers.
export async function connectCDP(baseURL) {
	const version = await (await fetch(`${baseURL}/json/version`)).json();
	const ws = new WebSocket(version.webSocketDebuggerUrl);

	await new Promise((resolve, reject) => {
		ws.addEventListener("open", resolve, { once: true });
		ws.addEventListener("error", reject, { once: true });
	});

	let nextID = 0;
	const pending = new Map();
	const listeners = new Map();

	ws.addEventListener("message", (event) => {
		const message = JSON.parse(event.data);
		if (message.method) {
			const handlers = listeners.get(message.method);
			if (handlers) {
				for (const handler of [...handlers]) {
					handler(message.params, message.sessionId);
				}
			}
		}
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

	function on(method, handler) {
		const handlers = listeners.get(method) ?? new Set();
		handlers.add(handler);
		listeners.set(method, handlers);
		return () => {
			handlers.delete(handler);
			if (handlers.size === 0) {
				listeners.delete(method);
			}
		};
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
				await sleep(100);
			}
			throw new Error(`timed out waiting for ${label}`);
		}

		return {
			evaluate,
			waitFor,
			sessionId,
			send: (method, params = {}) => send(method, params, sessionId),
		};
	}

	return {
		open,
		on,
		send,
		close: () => ws.close(),
	};
}


export async function makeTempDir(prefix = "fgce-ui-") {
	return mkdtemp(join(tmpdir(), prefix));
}

export async function removeTempDir(dir) {
	await rm(dir, { recursive: true, force: true });
}
