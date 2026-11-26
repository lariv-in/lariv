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
  return fragmentFromResponse(response.status, await response.text());
}

/**
 * Send a body with XMLHttpRequest, so the upload can report progress.
 * method defaults to POST; forms pass their own method (e.g. QUERY).
 * onUploadProgress(loaded, total) runs as the request body is sent.
 * Resolves like fetchFragment: null after a redirect, otherwise { status, nodes }.
 */
export function postFragment(url, body, { method = "POST", onUploadProgress } = {}) {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(method, url);
    xhr.responseType = "text";
    if (onUploadProgress) {
      xhr.upload.onprogress = (event) => {
        if (event.lengthComputable) onUploadProgress(event.loaded, event.total);
      };
    }
    xhr.onload = () => {
      const requested = new URL(url, location.href).href;
      if (xhr.responseURL && xhr.responseURL !== requested) {
        location.assign(xhr.responseURL);
        resolve(null);
        return;
      }
      resolve(fragmentFromResponse(xhr.status, xhr.responseText));
    };
    xhr.onerror = () => reject(new TypeError("network request failed"));
    xhr.send(body);
  });
}

function fragmentFromResponse(status, text) {
  const doc = new DOMParser().parseFromString(text, "text/html");
  for (const node of Array.from(doc.head.childNodes)) {
    if (node instanceof HTMLScriptElement) {
      loadScript(node);
    }
  }
  const nodes = [];
  for (const node of Array.from(doc.body.childNodes)) {
    if (node instanceof HTMLScriptElement) {
      loadScript(node);
    } else {
      nodes.push(node);
    }
  }
  return { status, nodes };
}

// Scripts from DOMParser are marked unexecutable, so copy each one into
// document.head as a live element. Skips a src that is already loaded.
function loadScript(parsed) {
  // The route data block is not code, and the page already holds its own copy.
  if (parsed.type === "application/json") return;
  const src = parsed.getAttribute("src");
  if (src && Array.from(document.head.querySelectorAll("script[src]")).some((s) => s.getAttribute("src") === src)) {
    return;
  }
  const script = document.createElement("script");
  for (const { name, value } of Array.from(parsed.attributes)) script.setAttribute(name, value);
  script.textContent = parsed.textContent;
  document.head.appendChild(script);
}
