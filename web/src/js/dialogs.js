// Save and output dialog behavior: opening after an htmx swap, filling the
// edited row values, and forwarding the current directory/name to the server.

import { openDialog } from "./dom.js";

function saveDialog() {
	return document.getElementById("save-dialog");
}

function outputDialog() {
	return document.getElementById("output-dialog");
}

export function findRow(id) {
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

// configureDialogRequest adds the live field values to a dialog request.
// It returns true when the source belongs to one of the dialogs.
export function configureDialogRequest(source, url, row) {
	const nameInput = row && row.querySelector("[data-filename-input]");

	if (source.matches("[data-output-dialog]")) {
		const outputInput = document.getElementById("output-dir");
		const dir = outputInput ? outputInput.value.trim() : "";
		if (dir) {
			url.searchParams.set("dir", dir);
		}
		return true;
	}

	if (!source.matches("[data-save-dialog]")) {
		return false;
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
	return true;
}

// openDialogForRoot opens a dialog that htmx just filled. It returns true when
// the swap landed in the save or output dialog.
export function openDialogForRoot(root) {
	const dialog = saveDialog();
	if (dialog && (root === dialog || dialog.contains(root)) &&
		dialog.querySelector("[data-save-dialog-content]")) {
		openDialog(dialog);
		return true;
	}

	const picker = outputDialog();
	if (picker && (root === picker || picker.contains(root)) &&
		picker.querySelector("[data-output-dialog-content]")) {
		openDialog(picker);
		return true;
	}
	return false;
}

// handleDialogClick applies a dialog confirmation or cancellation. It returns
// true when the click belonged to a dialog.
export function handleDialogClick(target) {
	const picker = outputDialog();
	if (picker) {
		if (target.closest("[data-output-cancel]")) {
			if (picker.open) {
				picker.close();
			}
			return true;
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
			return true;
		}
	}

	const dialog = saveDialog();
	if (!dialog) {
		return false;
	}

	if (target.closest("[data-save-cancel]")) {
		if (dialog.open) {
			dialog.close();
		}
		return true;
	}

	const confirm = target.closest("[data-save-confirm]");
	if (!confirm) {
		return false;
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
	return true;
}
