// Pure matching and status-text helpers for the character-list filter. The
// DOM wiring lives in roster.js; keeping the rules here lets Node exercise
// them without a browser or a fake document.

export function normalizeQuery(value) {
	return String(value ?? "").trim().toLowerCase();
}

// matchesSearch compares the server-rendered, lowercased data-search value
// against a user query after normalizing case and surrounding whitespace.
export function matchesSearch(search, query) {
	const needle = normalizeQuery(query);
	if (!needle) {
		return true;
	}
	return String(search ?? "").toLowerCase().includes(needle);
}

export function statusText(selected, shown, total) {
	return `${selected} selected · ${shown} shown of ${total}`;
}

const api = { matchesSearch, normalizeQuery, statusText };

export default api;
