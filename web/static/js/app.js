// Focus, announcement, save-dialog, and download-filename glue for the
// embedded htmx UI. Business logic stays on the server.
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

	function saveDialog() {
		return document.getElementById("save-dialog");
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

		const dialog = saveDialog();
		if (dialog && (root === dialog || dialog.contains(root)) &&
			dialog.querySelector("[data-save-dialog-content]")) {
			if (!dialog.open) {
				if (typeof dialog.showModal === "function") {
					dialog.showModal();
				} else {
					dialog.setAttribute("open", "");
				}
			}
			focusAutofocus(dialog);
			return;
		}

		focusAutofocus(root);
	});

	document.addEventListener("click", (event) => {
		const target = event.target;
		if (!target || typeof target.closest !== "function") {
			return;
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

	if (document.readyState === "loading") {
		document.addEventListener("DOMContentLoaded", () => focusAutofocus(document));
	} else {
		focusAutofocus(document);
	}
})();
