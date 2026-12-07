// Focus, announcement, save-dialog, download-filename, roster filter, and
// lazy XML highlighting glue for the embedded htmx UI. Business logic stays on
// the server.
(() => {
	"use strict";

	document.documentElement.classList.add("fgce-js");

	function focusAutofocus(root) {
		if (!root || typeof root.querySelector !== "function") {
			return;
		}
		const target = root.querySelector("[data-autofocus]");
		if (target) {
			target.focus();
		}
	}

	// Highlight the filtered XML only when its disclosure opens. Prism is
	// loaded with data-manual so large previews stay cheap until requested.
	// Re-running is safe and keeps the highlight correct after an htmx morph.
	function highlightXML(details) {
		const code = details.querySelector("code.language-xml");
		if (!code || !window.Prism || typeof window.Prism.highlightElement !== "function") {
			return;
		}
		window.Prism.highlightElement(code);
	}

	function wireXMLDisclosures(root) {
		if (!root || typeof root.querySelectorAll !== "function") {
			return;
		}
		const disclosures = [];
		if (typeof root.matches === "function" && root.matches(".fgce-disclosure")) {
			disclosures.push(root);
		}
		for (const details of root.querySelectorAll(".fgce-disclosure")) {
			disclosures.push(details);
		}
		for (const details of disclosures) {
			if (details.dataset.xmlWired === "true") {
				continue;
			}
			details.dataset.xmlWired = "true";
			details.addEventListener("toggle", () => {
				if (details.open) {
					highlightXML(details);
				}
			});
			if (details.open) {
				highlightXML(details);
			}
		}
	}

	function saveDialog() {
		return document.getElementById("save-dialog");
	}

	function outputDialog() {
		return document.getElementById("output-dialog");
	}

	// openDialog shows a dialog that htmx just filled and moves focus to the
	// component's [data-autofocus] target.
	function openDialog(dialog) {
		if (!dialog.open) {
			if (typeof dialog.showModal === "function") {
				dialog.showModal();
			} else {
				dialog.setAttribute("open", "");
			}
		}
		focusAutofocus(dialog);
	}

	function findRow(id) {
		if (!id) {
			return null;
		}
		const rows = document.querySelectorAll("[data-character-row]");
		for (const row of rows) {
			if (row.getAttribute("data-character-row") === id) {
				return row;
			}
		}
		return null;
	}

	// Filter, sort, and selection tools for the character list. The list is
	// server-rendered; filtering only toggles `hidden`, sorting moves the
	// existing rows, and neither touches checkbox state, filename inputs, or
	// directory inputs.
	function wireCharacterTools(root) {
		const rules = window.FGCECharacterFilter;
		const sorter = window.FGCECharacterSort;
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
			setUpCharacterTools(toolbar, rules, sorter);
		}
	}

	function setUpCharacterTools(toolbar, rules, sorter) {
		const form = toolbar.closest("form");
		const input = toolbar.querySelector("[data-character-filter]");
		const status = toolbar.querySelector("[data-character-status]");
		const selectShown = toolbar.querySelector("[data-select-shown]");
		const clearSelection = toolbar.querySelector("[data-clear-selection]");
		const sortSelect = toolbar.querySelector("[data-character-sort]");
		const empty = form && form.querySelector("[data-character-empty]");
		const clearFilter = empty && empty.querySelector("[data-clear-filter]");
		if (!form || !input || !status || !rules) {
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
			status.textContent = rules.statusText(selected, shown, rows.length);
		}

		function applyFilter() {
			const query = rules.normalizeQuery(input.value);
			shown = 0;
			for (const row of rows) {
				const visible = rules.matchesSearch(row.getAttribute("data-search"), query);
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

		if (sorter && sortSelect && typeof sorter.sortCharacters === "function") {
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

	// Pass the row's current filename to the preview so its Download XML link
	// honors the edited name, and to the Browse dialog so it opens on the value
	// the user is editing.
	document.addEventListener("htmx:config:request", (event) => {
		const ctx = event.detail && event.detail.ctx;
		const source = ctx && ctx.sourceElement;
		if (!ctx || !source) {
			return;
		}

		const row = source.closest("[data-character-row]");
		const url = new URL(ctx.request.action, window.location.href);
		const nameInput = row && row.querySelector("[data-filename-input]");

		if (source.matches(".fgce-character-link")) {
			if (nameInput && nameInput.value.trim()) {
				url.searchParams.set("name", nameInput.value.trim());
			}
			ctx.request.action = url.pathname + url.search;
			return;
		}

		if (source.matches("[data-output-dialog]")) {
			const outputInput = document.getElementById("output-dir");
			const dir = outputInput ? outputInput.value.trim() : "";
			if (dir) {
				url.searchParams.set("dir", dir);
			}
			ctx.request.action = url.pathname + url.search;
			return;
		}

		if (!source.matches("[data-save-dialog]")) {
			return;
		}
		if (nameInput) {
			url.searchParams.set("name", nameInput.value);
		}

		const dirInput = row && row.querySelector("[data-dir-input]");
		const outputInput = document.getElementById("output-dir");
		let dir = dirInput ? dirInput.value.trim() : "";
		if (!dir && outputInput) {
			dir = outputInput.value.trim();
		}
		if (dir) {
			url.searchParams.set("dir", dir);
		}

		ctx.request.action = url.pathname + url.search;
	});

	document.addEventListener("htmx:after:swap", (event) => {
		const ctx = event.detail && event.detail.ctx;
		const root = ctx && ctx.target
			? ctx.target
			: event.detail && event.detail.elt
				? event.detail.elt
				: event.target;

		wireXMLDisclosures(root);
		wireCharacterTools(root);

		const dialog = saveDialog();
		if (dialog && (root === dialog || dialog.contains(root)) &&
			dialog.querySelector("[data-save-dialog-content]")) {
			openDialog(dialog);
			return;
		}

		const picker = outputDialog();
		if (picker && (root === picker || picker.contains(root)) &&
			picker.querySelector("[data-output-dialog-content]")) {
			openDialog(picker);
			return;
		}

		focusAutofocus(root);
	});

	document.addEventListener("click", (event) => {
		const target = event.target;
		if (!target || typeof target.closest !== "function") {
			return;
		}

		const picker = outputDialog();
		if (picker) {
			if (target.closest("[data-output-cancel]")) {
				if (picker.open) {
					picker.close();
				}
				return;
			}

			const directory = target.closest("[data-output-confirm]");
			if (directory) {
				const field = document.getElementById("output-dir");
				if (picker.open) {
					picker.close();
				}
				if (field) {
					field.value = directory.getAttribute("data-dir") || "";
					field.focus();
				}
				return;
			}
		}

		const dialog = saveDialog();
		if (!dialog) {
			return;
		}

		if (target.closest("[data-save-cancel]")) {
			if (dialog.open) {
				dialog.close();
			}
			return;
		}

		const confirm = target.closest("[data-save-confirm]");
		if (!confirm) {
			return;
		}

		const content = dialog.querySelector("[data-save-dialog-content]");
		const row = findRow(content && content.getAttribute("data-character-id"));
		const nameInput = dialog.querySelector("#save-dialog-filename");
		if (row) {
			const filenameField = row.querySelector("[data-filename-input]");
			const dirField = row.querySelector("[data-dir-input]");
			if (filenameField && nameInput) {
				filenameField.value = nameInput.value;
			}
			if (dirField) {
				dirField.value = confirm.getAttribute("data-dir") || "";
			}
		}
		if (dialog.open) {
			dialog.close();
		}
	});

	function boot() {
		focusAutofocus(document);
		wireXMLDisclosures(document);
		wireCharacterTools(document);
	}

	if (document.readyState === "loading") {
		document.addEventListener("DOMContentLoaded", boot);
	} else {
		boot();
	}
})();
