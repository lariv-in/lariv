/**
 * Fetch a fragment for partial updates.
 * On redirect, assigns location and returns null.
 * Otherwise returns { status, nodes } from the response body children.
 */
export async function fetchFragment(url, init = {}) {
  const response = await fetch(url, init);
  if (response.redirected) {
    location.assign(response.url);
    return null;
  }
  const text = await response.text();
  const doc = new DOMParser().parseFromString(text, "text/html");
  const nodes = Array.from(doc.body.childNodes);
  return { status: response.status, nodes };
}
