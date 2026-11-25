{
  const href = "https://api.fontshare.com/v2/css?f[]=satoshi@400,500,700&display=swap";
  if (!document.querySelector("link[data-lariv-font='satoshi']")) {
    const link = document.createElement("link");
    link.rel = "stylesheet";
    link.href = href;
    link.dataset.larivFont = "satoshi";
    document.head.appendChild(link);
  }
}

const icons = new Map();

// The route templates come from the data block Document writes into the page, so the icon path is
// never hardcoded here. The {name} placeholder is filled per icon.
let routes;
function routeTemplates() {
  if (!routes) {
    routes = JSON.parse(document.querySelector("script[data-lariv-routes]").textContent);
  }
  return routes;
}

export function loadIcon(name) {
  if (!icons.has(name)) {
    const url = routeTemplates().icon.replace("{name}", encodeURIComponent(name));
    const pending = fetch(url).then((response) => {
      if (!response.ok) {
        icons.delete(name);
        throw new Error(response.statusText);
      }
      return response.text();
    });
    icons.set(name, pending);
  }
  return icons.get(name);
}
