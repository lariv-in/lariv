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

export function loadIcon(name) {
  if (!icons.has(name)) {
    const pending = fetch(`/web-components/icons/${encodeURIComponent(name)}`).then((response) => {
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
