/**
 * Fetch a fragment for partial updates.
 * On redirect, assigns location and returns null.
 * Otherwise returns { status, nodes } from the response body children.
 * Script tags are moved to document.head so their components register.
 */
export async function fetchFragment(url, init = {}) {
  const response = await fetch(url, init);
  if (response.redirected) {
    location.assign(response.url);
    return null;
  }
  const text = await response.text();
  const doc = new DOMParser().parseFromString(text, "text/html");
  const nodes = [];
  for (const node of Array.from(doc.body.childNodes)) {
    if (node instanceof HTMLScriptElement) {
      loadScript(node);
    } else {
      nodes.push(node);
    }
  }
  return { status: response.status, nodes };
}

// Scripts from DOMParser are marked unexecutable, so copy each one into
// document.head as a live element. Skips a src that is already loaded.
function loadScript(parsed) {
  const src = parsed.getAttribute("src");
  if (src && Array.from(document.head.querySelectorAll("script[src]")).some((s) => s.getAttribute("src") === src)) {
    return;
  }
  const script = document.createElement("script");
  for (const { name, value } of Array.from(parsed.attributes)) script.setAttribute(name, value);
  script.textContent = parsed.textContent;
  document.head.appendChild(script);
}
