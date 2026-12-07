// Entry point for the embedded htmx UI: boot wiring, htmx request/swap glue,
// and dialog click delegation. Business logic stays on the server; the roster,
// dialog, bulk-rename, and XML helpers live in their own modules and are
// bundled into this one served file.

import { focusAutofocus } from "./dom.js";
import {
	configureDialogRequest,
	handleDialogClick,
	openDialogForRoot,
} from "./dialogs.js";
import { wireCharacterTools } from "./roster.js";
import { wireBulkRename } from "./bulk-rename.js";
import { wireXMLDisclosures } from "./xml.js";

document.documentElement.classList.add("fgce-js");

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

	if (configureDialogRequest(source, url, row)) {
		ctx.request.action = url.pathname + url.search;
	}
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

	if (openDialogForRoot(root)) {
		return;
	}

	focusAutofocus(root);
});

document.addEventListener("click", (event) => {
	const target = event.target;
	if (target && typeof target.closest === "function") {
		handleDialogClick(target);
	}
});

function boot() {
	focusAutofocus(document);
	wireXMLDisclosures(document);
	wireCharacterTools(document);
	wireBulkRename();
}

if (document.readyState === "loading") {
	document.addEventListener("DOMContentLoaded", boot);
} else {
	boot();
}
