// Shared focus helpers for the native dialogs and htmx swaps.

export function focusAutofocus(root) {
	if (!root || typeof root.querySelector !== "function") {
		return;
	}
	const target = root.querySelector("[data-autofocus]");
	if (target) {
		target.focus();
	}
}

// openDialog shows a dialog that htmx just filled and moves focus to the
// component's [data-autofocus] target.
export function openDialog(dialog) {
	if (!dialog.open) {
		if (typeof dialog.showModal === "function") {
			dialog.showModal();
		} else {
			dialog.setAttribute("open", "");
		}
	}
	focusAutofocus(dialog);
}
