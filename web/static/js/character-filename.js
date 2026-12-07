// Pure filename-pattern expansion for the bulk-rename dialog. The Go
// implementation in internal/character/output.go is authoritative; this mirror
// lets the dialog preview names without a round trip. app.js owns the DOM.
(() => {
	"use strict";

	const MAX_BYTES = 255;
	const RESERVED = new Set([
		"CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9",
	]);

	function sanitizeToken(value) {
		return String(value ?? "")
			.trim()
			.replace(/[\u0000-\u001f\u007f/\\]/g, "-");
	}

	function byteLength(value) {
		if (typeof TextEncoder === "function") {
			return new TextEncoder().encode(value).length;
		}
		return unescape(encodeURIComponent(value)).length;
	}

	function failure(message) {
		return { name: "", error: message };
	}

	// expandPattern mirrors character.FilenameFromPattern: trim the pattern,
	// reject separators and extensions, expand the four tokens, append .xml, and
	// apply the NormalizeFilename checks the server repeats.
	function expandPattern(pattern, values) {
		const raw = String(pattern ?? "").trim();
		if (!raw) {
			return failure("Enter a filename pattern.");
		}
		if (raw.includes("\u0000")) {
			return failure("The pattern contains a NUL byte.");
		}
		if (raw.includes("/") || raw.includes("\\")) {
			return failure("Patterns cannot contain path separators.");
		}
		if (raw.toLowerCase().includes(".xml")) {
			return failure("Do not include .xml; the extension is added automatically.");
		}

		const id = sanitizeToken(values?.id);
		const table = {
			campaign: sanitizeToken(values?.campaign) || "character",
			id,
			level: sanitizeToken(values?.level) || "0",
			name: sanitizeToken(values?.name) || id,
		};

		let expanded = "";
		for (let i = 0; i < raw.length; ) {
			const char = raw[i];
			if (char === "{") {
				const end = raw.indexOf("}", i + 1);
				if (end < 0) {
					return failure("Close the pattern token.");
				}
				const token = raw.slice(i + 1, end);
				if (!Object.prototype.hasOwnProperty.call(table, token)) {
					return failure(`Unknown pattern token {${token}}.`);
				}
				expanded += table[token];
				i = end + 1;
				continue;
			}
			if (char === "}") {
				return failure("Unexpected } in the pattern.");
			}
			expanded += char;
			i += 1;
		}

		const name = `${expanded}.xml`;
		if (name.startsWith(".")) {
			return failure("Do not start a file name with a dot.");
		}
		if (name.endsWith(".") || name.endsWith(" ")) {
			return failure("Do not end a file name with a dot or space.");
		}
		const stem = name.slice(0, -4);
		const device = stem.split(".")[0].replace(/[ .]+$/, "").toUpperCase();
		if (RESERVED.has(device)) {
			return failure(`"${device}" is a reserved device name.`);
		}
		if (byteLength(name) > MAX_BYTES) {
			return failure(`File names must be ${MAX_BYTES} bytes or fewer.`);
		}
		return { name, error: "" };
	}

	// previewPattern validates every selected value but returns only the first
	// limit names, matching what the dialog shows.
	function previewPattern(pattern, values, limit = 3) {
		const list = Array.isArray(values) ? values : [];
		if (list.length === 0) {
			return { names: [], total: 0, error: "Select at least one character." };
		}
		const names = [];
		for (const value of list) {
			const result = expandPattern(pattern, value);
			if (result.error) {
				return { names: [], total: list.length, error: result.error };
			}
			if (names.length < limit) {
				names.push(result.name);
			}
		}
		return { names, total: list.length, error: "" };
	}

	const api = { expandPattern, previewPattern, sanitizeToken };

	if (typeof module === "object" && module.exports) {
		module.exports = api;
	} else {
		globalThis.FGCECharacterFilename = api;
	}
})();
