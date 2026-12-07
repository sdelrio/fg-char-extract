// Filter, sort, and selection tools for the character list. The list is
// server-rendered; filtering only toggles `hidden`, sorting moves the existing
// rows, and neither touches checkbox state, filename inputs, or directory
// inputs.

import filter from "./filter.js";
import sorter from "./sort.js";
import { updateBulkRename } from "./bulk-rename.js";

export function wireCharacterTools(root) {
	if (!root || typeof root.querySelectorAll !== "function") {
		return;
	}

	const toolbars = [];
	if (typeof root.matches === "function" && root.matches("[data-character-toolbar]")) {
		toolbars.push(root);
	}
	for (const toolbar of root.querySelectorAll("[data-character-toolbar]")) {
		toolbars.push(toolbar);
	}

	for (const toolbar of toolbars) {
		if (toolbar.dataset.toolsWired === "true") {
			continue;
		}
		toolbar.dataset.toolsWired = "true";
		setUpCharacterTools(toolbar);
	}
}

function setUpCharacterTools(toolbar) {
	const form = toolbar.closest("form");
	const input = toolbar.querySelector("[data-character-filter]");
	const status = toolbar.querySelector("[data-character-status]");
	const selectShown = toolbar.querySelector("[data-select-shown]");
	const clearSelection = toolbar.querySelector("[data-clear-selection]");
	const sortSelect = toolbar.querySelector("[data-character-sort]");
	const empty = form && form.querySelector("[data-character-empty]");
	const clearFilter = empty && empty.querySelector("[data-clear-filter]");
	if (!form || !input || !status) {
		return;
	}

	const rows = Array.from(form.querySelectorAll("[data-character-row]"));
	const sortItems = rows.map((row, index) => ({
		row,
		index,
		name: row.getAttribute("data-sort-name") || "",
		id: row.getAttribute("data-sort-id") ||
			row.getAttribute("data-character-row") || "",
		level: row.getAttribute("data-sort-level") || "",
		className: row.getAttribute("data-sort-class") || "",
	}));
	let shown = rows.length;
	let debounce;

	function checkbox(row) {
		return row.querySelector('input[name="id"]');
	}

	function setChecked(row, checked) {
		const box = checkbox(row);
		if (box) {
			box.checked = checked;
		}
	}

	function isChecked(row) {
		const box = checkbox(row);
		return !!(box && box.checked);
	}

	function refreshStatus() {
		const selected = rows.filter(isChecked).length;
		status.textContent = filter.statusText(selected, shown, rows.length);
		updateBulkRename();
	}

	function applyFilter() {
		const query = filter.normalizeQuery(input.value);
		shown = 0;
		for (const row of rows) {
			const visible = filter.matchesSearch(row.getAttribute("data-search"), query);
			row.hidden = !visible;
			if (visible) {
				shown += 1;
			}
		}
		if (empty) {
			empty.hidden = !(query !== "" && shown === 0);
		}
		refreshStatus();
	}

	function applySort() {
		const list = form.querySelector(".fgce-character-list");
		if (!list) {
			return;
		}
		const emptyRow = list.querySelector("[data-character-empty]");
		const fragment = document.createDocumentFragment();
		for (const item of sorter.sortCharacters(sortItems, sortSelect.value)) {
			fragment.appendChild(item.row);
		}
		list.insertBefore(fragment, emptyRow);
	}

	input.addEventListener("input", () => {
		clearTimeout(debounce);
		debounce = setTimeout(applyFilter, 150);
	});
	input.addEventListener("keydown", (event) => {
		if (event.key === "Enter") {
			event.preventDefault();
		}
	});

	if (selectShown) {
		selectShown.addEventListener("click", () => {
			for (const row of rows) {
				if (!row.hidden) {
					setChecked(row, true);
				}
			}
			refreshStatus();
		});
	}
	if (clearSelection) {
		clearSelection.addEventListener("click", () => {
			for (const row of rows) {
				setChecked(row, false);
			}
			refreshStatus();
		});
	}
	if (clearFilter) {
		clearFilter.addEventListener("click", () => {
			input.value = "";
			applyFilter();
			input.focus();
		});
	}
	form.addEventListener("change", (event) => {
		const target = event.target;
		if (target && typeof target.matches === "function" &&
			target.matches('input[name="id"]')) {
			refreshStatus();
		}
	});

	if (sortSelect && typeof sorter.sortCharacters === "function") {
		sortSelect.addEventListener("change", () => {
			applySort();
			applyFilter();
		});
		if (!sortSelect.disabled && sortSelect.value !== "document") {
			applySort();
		}
	}

	applyFilter();
}
