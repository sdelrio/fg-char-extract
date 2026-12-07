import assert from "node:assert/strict";
import { test } from "node:test";

import filter from "../web/static/js/character-filter.js";

test("normalizeQuery trims and lowercases", () => {
	assert.equal(filter.normalizeQuery("  BARBARIAN  "), "barbarian");
	assert.equal(filter.normalizeQuery(null), "");
	assert.equal(filter.normalizeQuery(undefined), "");
});

test("matchesSearch matches name, ID, and class case-insensitively", () => {
	const search = "alice id-1 barbarian 4 / wizard 3";

	assert.equal(filter.matchesSearch(search, "ALICE"), true);
	assert.equal(filter.matchesSearch(search, "ID-1"), true);
	assert.equal(filter.matchesSearch(search, "wizard"), true);
	assert.equal(filter.matchesSearch(search, "barbarian 4"), true);
	assert.equal(filter.matchesSearch(search, "rogue"), false);
});

test("matchesSearch treats a blank query as a match", () => {
	assert.equal(filter.matchesSearch("alice id-1", ""), true);
	assert.equal(filter.matchesSearch("alice id-1", "   "), true);
	assert.equal(filter.matchesSearch(null, ""), true);
	assert.equal(filter.matchesSearch(null, "alice"), false);
});

test("statusText reports selected, shown, and total", () => {
	assert.equal(filter.statusText(3, 12, 42), "3 selected · 12 shown of 42");
	assert.equal(filter.statusText(0, 0, 1), "0 selected · 0 shown of 1");
});
