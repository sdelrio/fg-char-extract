// Lazy Prism highlighting for the filtered XML disclosure.

// Highlight the filtered XML only when its disclosure opens. Prism is loaded
// with data-manual so large previews stay cheap until requested. Re-running is
// safe and keeps the highlight correct after an htmx morph.
function highlightXML(details) {
	const code = details.querySelector("code.language-xml");
	if (!code || !window.Prism || typeof window.Prism.highlightElement !== "function") {
		return;
	}
	window.Prism.highlightElement(code);
}

export function wireXMLDisclosures(root) {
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
