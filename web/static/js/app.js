// Focus and announcement glue for the embedded htmx UI.
// Business logic stays on the server.
(() => {
	"use strict";

	function focusAutofocus(root) {
		if (!root || typeof root.querySelector !== "function") {
			return;
		}
		const target = root.querySelector("[data-autofocus]");
		if (target) {
			target.focus();
		}
	}

	document.addEventListener("htmx:after:swap", (event) => {
		const root = event.detail && event.detail.elt ? event.detail.elt : event.target;
		focusAutofocus(root);
	});

	if (document.readyState === "loading") {
		document.addEventListener("DOMContentLoaded", () => focusAutofocus(document));
	} else {
		focusAutofocus(document);
	}
})();
