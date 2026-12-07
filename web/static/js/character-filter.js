// Pure matching and status-text helpers for the character-list filter.
// app.js owns the DOM wiring; keeping the rules here lets Node exercise them
// without a browser or a fake document.
(() => {
	"use strict";

	function normalizeQuery(value) {
		return String(value ?? "").trim().toLowerCase();
	}

	// matchesSearch compares the server-rendered, lowercased data-search value
	// against a user query after normalizing case and surrounding whitespace.
	function matchesSearch(search, query) {
		const needle = normalizeQuery(query);
		if (!needle) {
			return true;
		}
		return String(search ?? "").toLowerCase().includes(needle);
	}

	function statusText(selected, shown, total) {
		return `${selected} selected · ${shown} shown of ${total}`;
	}

	const api = { matchesSearch, normalizeQuery, statusText };

	if (typeof module === "object" && module.exports) {
		module.exports = api;
	} else {
		globalThis.FGCECharacterFilter = api;
	}
})();
