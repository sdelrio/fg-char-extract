import assert from "node:assert/strict";
import { test } from "node:test";

import sorter from "../web/static/js/character-sort.js";

const rows = [
	{ name: "Zed", id: "id-3", level: "2", className: "Wizard 2", index: 0 },
	{ name: "Alice", id: "id-1", level: "10", className: "Barbarian 4 / Wizard 6", index: 1 },
	{ name: "Bob", id: "id-2", level: "", className: "Level 0", index: 2 },
];

function names(items) {
	return items.map((item) => item.name);
}

test("document order keeps the original index order", () => {
	assert.deepEqual(names(sorter.sortCharacters(rows, "document")), ["Zed", "Alice", "Bob"]);
	assert.deepEqual(names(sorter.sortCharacters(rows, "nope")), ["Zed", "Alice", "Bob"]);
});

test("name sorts ascending and descending", () => {
	assert.deepEqual(names(sorter.sortCharacters(rows, "name")), ["Alice", "Bob", "Zed"]);
	assert.deepEqual(names(sorter.sortCharacters(rows, "name-desc")), ["Zed", "Bob", "Alice"]);
});

test("level sorts numerically with missing levels treated as zero", () => {
	assert.deepEqual(names(sorter.sortCharacters(rows, "level-desc")), ["Alice", "Zed", "Bob"]);
	assert.deepEqual(names(sorter.sortCharacters(rows, "level-asc")), ["Bob", "Zed", "Alice"]);
});

test("class sorts by the rendered badge summary", () => {
	assert.deepEqual(names(sorter.sortCharacters(rows, "class")), ["Alice", "Bob", "Zed"]);
});

test("tie-breakers use display name then ID and keep equal rows stable", () => {
	const tied = [
		{ name: "Same", id: "id-2", level: "1", className: "Fighter 1", index: 0 },
		{ name: "Same", id: "id-1", level: "1", className: "Fighter 1", index: 1 },
		{ name: "same", id: "id-1", level: "1", className: "Fighter 1", index: 2 },
	];
	assert.deepEqual(
		sorter.sortCharacters(tied, "name").map((item) => item.index),
		[1, 2, 0],
	);
});

test("sorting does not mutate the input array", () => {
	const copy = rows.slice();
	const sorted = sorter.sortCharacters(rows, "name");
	assert.deepEqual(rows, copy);
	assert.notEqual(sorted, rows);
	assert.deepEqual(names(rows), ["Zed", "Alice", "Bob"]);
});
