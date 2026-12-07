import assert from "node:assert/strict";
import { test } from "node:test";

import filename from "../web/static/js/character-filename.js";

const alice = { name: "Alice", id: "id-1", level: "4", campaign: "db" };

test("expandPattern expands the four supported tokens", () => {
	assert.deepEqual(filename.expandPattern("{campaign}_{id}_{level}", alice), {
		name: "db_id-1_4.xml",
		error: "",
	});
	assert.deepEqual(filename.expandPattern("{name}_{id}", alice), {
		name: "Alice_id-1.xml",
		error: "",
	});
	assert.deepEqual(filename.expandPattern("session-{name}", alice), {
		name: "session-Alice.xml",
		error: "",
	});
});

test("expandPattern falls back for empty tokens", () => {
	assert.equal(
		filename.expandPattern("{name}_{id}", { name: "  ", id: "id-2", level: "", campaign: "" }).name,
		"id-2_id-2.xml",
	);
	assert.equal(
		filename.expandPattern("{id}_{level}", { name: "Bob", id: "id-2", level: " ", campaign: "db" }).name,
		"id-2_0.xml",
	);
	assert.equal(
		filename.expandPattern("{campaign}", { name: "Bob", id: "id-2", level: "1", campaign: "" }).name,
		"character.xml",
	);
});

test("sanitizeToken trims and replaces separators and control characters", () => {
	assert.equal(filename.sanitizeToken("  A/B\\C  "), "A-B-C");
	assert.equal(filename.sanitizeToken("A\tB\nC"), "A-B-C");
	assert.equal(filename.sanitizeToken(null), "");
});

test("expandPattern rejects invalid patterns", () => {
	for (const pattern of [
		"   ",
		"{nope}",
		"{name",
		"name}",
		"a/b",
		"a\\b",
		"{name}.xml",
		"{name}.XML",
		"CON",
		".{name}",
		"a".repeat(252),
	]) {
		const result = filename.expandPattern(pattern, alice);
		assert.notEqual(result.error, "", `pattern ${JSON.stringify(pattern)} was accepted`);
		assert.equal(result.name, "");
	}
});

test("expandPattern accepts a 255-byte name", () => {
	assert.deepEqual(filename.expandPattern("a".repeat(251), alice), {
		name: `${"a".repeat(251)}.xml`,
		error: "",
	});
});

test("previewPattern lists the first three expansions and counts all", () => {
	const values = [
		alice,
		{ name: "Bob", id: "id-2", level: "5", campaign: "db" },
		{ name: "Cara", id: "id-3", level: "2", campaign: "db" },
		{ name: "Dan", id: "id-4", level: "1", campaign: "db" },
	];
	assert.deepEqual(filename.previewPattern("{name}", values, 3), {
		names: ["Alice.xml", "Bob.xml", "Cara.xml"],
		total: 4,
		error: "",
	});
	assert.equal(filename.previewPattern("{name}", [], 3).error, "Select at least one character.");
});

test("previewPattern reports an invalid expansion", () => {
	const values = [alice, { name: "", id: "", level: "", campaign: "db" }];
	const result = filename.previewPattern("{nope}", values, 3);
	assert.notEqual(result.error, "");
	assert.deepEqual(result.names, []);
});
