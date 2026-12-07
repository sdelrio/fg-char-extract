// Bulk rename: the dialog lives outside #extract-form, so this module mirrors
// the live selection and per-row edits into hidden inputs before submitting.

import { openDialog } from "./dom.js";
import filename from "./filename.js";

function bulkRenameDialog() {
	return document.getElementById("bulk-rename-dialog");
}

function bulkRenameForm() {
	const dialog = bulkRenameDialog();
	return dialog && dialog.querySelector("[data-bulk-rename-form]");
}

function selectedRows() {
	const form = document.getElementById("extract-form");
	if (!form) {
		return [];
	}
	return Array.from(form.querySelectorAll("[data-character-row]")).filter((row) => {
		const box = row.querySelector('input[name="id"]');
		return !!(box && box.checked);
	});
}

function rowValues(row) {
	const form = bulkRenameForm();
	const box = row.querySelector('input[name="id"]');
	return {
		name: row.getAttribute("data-sort-name") || "",
		id: box ? box.value : "",
		level: row.getAttribute("data-sort-level") || "",
		campaign: form ? form.getAttribute("data-campaign-stem") || "" : "",
	};
}

// syncBulkState mirrors the extraction form into the dialog's hidden inputs,
// including filtered-out selections, per-row filenames, directories, and the
// output directory.
function syncBulkState() {
	const form = document.getElementById("extract-form");
	const state = document.querySelector("[data-bulk-form-state]");
	if (!form || !state) {
		return;
	}
	state.replaceChildren();
	const add = (name, value) => {
		const input = document.createElement("input");
		input.type = "hidden";
		input.name = name;
		input.value = value;
		state.appendChild(input);
	};

	const current = document.querySelector('[data-character-row][aria-current="true"]');
	if (current) {
		add("preview", current.getAttribute("data-character-row") || "");
	}
	for (const field of form.elements) {
		if (!field.name) {
			continue;
		}
		if (field.name === "out" || field.name.startsWith("file_") ||
			field.name.startsWith("dir_")) {
			add(field.name, field.value);
		}
	}
	for (const row of selectedRows()) {
		const box = row.querySelector('input[name="id"]');
		if (box) {
			add("id", box.value);
		}
	}
}

function bulkPreviewText(result) {
	if (result.error || result.names.length === 0) {
		return "";
	}
	const shown = result.names.join(", ");
	const hidden = result.total - result.names.length;
	return hidden > 0 ? `${shown} … and ${hidden} more` : shown;
}

// updateBulkRename keeps the toolbar button, dialog scope, preview, error,
// and Apply state in sync with the live selection and pattern.
export function updateBulkRename() {
	const rows = selectedRows();
	const button = document.querySelector("[data-bulk-rename]");
	if (button) {
		button.disabled = rows.length === 0;
		button.title = rows.length === 0
			? "Select at least one character to rename."
			: "";
	}

	const form = bulkRenameForm();
	if (!form) {
		return;
	}
	const pattern = form.querySelector("[data-bulk-pattern]");
	const preview = form.querySelector("[data-bulk-preview]");
	const error = form.querySelector("[data-bulk-error]");
	const apply = form.querySelector("[data-bulk-apply]");
	const scope = form.querySelector("[data-bulk-scope]");
	if (!pattern || !preview || !error || !apply || !scope) {
		return;
	}

	scope.textContent = `Applies to ${rows.length} selected ${rows.length === 1 ? "character" : "characters"}`;
	const result = filename.previewPattern(
		pattern.value,
		rows.map(rowValues),
		3,
	);
	preview.textContent = bulkPreviewText(result);
	error.textContent = result.error;
	error.hidden = result.error === "";
	apply.disabled = rows.length === 0 || result.error !== "";
}

export function wireBulkRename() {
	const dialog = bulkRenameDialog();
	const form = bulkRenameForm();
	const open = document.querySelector("[data-bulk-rename]");
	if (!dialog || !form || !open) {
		return;
	}
	if (form.dataset.bulkWired === "true") {
		updateBulkRename();
		return;
	}
	form.dataset.bulkWired = "true";

	open.addEventListener("click", () => {
		syncBulkState();
		updateBulkRename();
		openDialog(dialog);
	});
	const cancel = form.querySelector("[data-bulk-cancel]");
	if (cancel) {
		cancel.addEventListener("click", () => {
			if (dialog.open) {
				dialog.close();
			}
		});
	}
	const pattern = form.querySelector("[data-bulk-pattern]");
	if (pattern) {
		pattern.addEventListener("input", updateBulkRename);
	}
	form.addEventListener("submit", (event) => {
		syncBulkState();
		updateBulkRename();
		const apply = form.querySelector("[data-bulk-apply]");
		if (apply && apply.disabled) {
			event.preventDefault();
		}
	});

	const extractForm = document.getElementById("extract-form");
	if (extractForm) {
		extractForm.addEventListener("change", updateBulkRename);
		extractForm.addEventListener("input", updateBulkRename);
	}
	updateBulkRename();
}
