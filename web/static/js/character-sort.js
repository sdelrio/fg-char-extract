// Pure roster sort comparators. app.js owns the DOM reordering; keeping the
// ordering rules here lets Node exercise them without a browser.
(() => {
	"use strict";

	function text(value) {
		return String(value ?? "");
	}

	function compareText(left, right) {
		return text(left).localeCompare(text(right), undefined, {
			sensitivity: "base",
		});
	}

	function levelValue(level) {
		const parsed = Number.parseInt(text(level).trim(), 10);
		return Number.isFinite(parsed) ? parsed : 0;
	}

	function compareName(left, right) {
		return compareText(left.name, right.name);
	}

	function compareLevel(left, right, direction) {
		const difference = levelValue(left.level) - levelValue(right.level);
		if (difference !== 0) {
			return difference * direction;
		}
		return compareName(left, right);
	}

	function compareClass(left, right) {
		return compareText(left.className, right.className) || compareName(left, right);
	}

	function compareDocument(left, right) {
		return (left.index ?? 0) - (right.index ?? 0);
	}

	function tieBreak(left, right) {
		return compareText(left.id, right.id) || compareDocument(left, right);
	}

	function comparator(mode) {
		switch (mode) {
			case "name":
				return (left, right) => compareName(left, right) || tieBreak(left, right);
			case "name-desc":
				return (left, right) => -compareName(left, right) || tieBreak(left, right);
			case "level-desc":
				return (left, right) => compareLevel(left, right, -1) || tieBreak(left, right);
			case "level-asc":
				return (left, right) => compareLevel(left, right, 1) || tieBreak(left, right);
			case "class":
				return (left, right) => compareClass(left, right) || tieBreak(left, right);
			default:
				return compareDocument;
		}
	}

	function sortCharacters(items, mode) {
		return items.slice().sort(comparator(mode));
	}

	const api = { sortCharacters };

	if (typeof module === "object" && module.exports) {
		module.exports = api;
	} else {
		globalThis.FGCECharacterSort = api;
	}
})();
