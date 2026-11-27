package lib

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lariv-in/lariv/core"
)

//go:embed assets/*
var catalogAssetsFS embed.FS

const (
	defaultThemeFontsCSS = "https://fonts.googleapis.com/css2?family=Fraunces:opsz,wght@9..144,500;600;700&family=Manrope:wght@400;500;600;700&display=swap"
	kdsThemeFontsCSS     = "https://fonts.googleapis.com/css2?family=Manrope:wght@400;500;600;700&family=Poppins:ital,wght@0,400;0,500;0,600;1,400;1,500&family=Rajdhani:wght@300;400;500;600;700&display=swap"
)

func mustAssetString(relPath string) (string, error) {
	data, err := catalogAssetsFS.ReadFile("assets/" + relPath)
	if err != nil {
		return "", fmt.Errorf("read embedded asset %s: %w", relPath, err)
	}
	return strings.TrimSpace(string(data)), nil
}

func isComponentType(typeID string) string {
	quoted, _ := json.Marshal(typeID)
	return "return !!(el && el.getAttribute && el.getAttribute('data-gjs-type') === " + string(quoted) + ");"
}

func componentEntry(typeID string, model map[string]any, view map[string]any) Component {
	c := Component{
		IsComponent: isComponentType(typeID),
		Model:       model,
	}
	if view != nil {
		c.View = view
	}
	return c
}

func srcURLTrait(name, label string) map[string]any {
	return map[string]any{
		"type":  "p_website.src-url",
		"name":  name,
		"label": label,
	}
}

func idTrait() map[string]any {
	return map[string]any{"type": "text", "name": "id", "label": "ID"}
}

func linkTargetTraits() []any {
	return []any{
		map[string]any{"type": "text", "name": "href", "label": "URL"},
		map[string]any{"type": "text", "name": "title", "label": "Title"},
		map[string]any{
			"type":  "select",
			"name":  "target",
			"label": "Target",
			"options": []any{
				map[string]any{"id": "", "label": "Same tab"},
				map[string]any{"id": "_blank", "label": "New tab"},
			},
		},
	}
}

func counterAttrsTraits() []any {
	return []any{
		map[string]any{"type": "number", "name": "data-value", "label": "Value"},
		map[string]any{"type": "number", "name": "data-duration", "label": "Duration (ms)"},
		map[string]any{"type": "text", "name": "data-suffix", "label": "Suffix"},
	}
}

func navbarTraits() []any {
	return []any{
		idTrait(),
		srcURLTrait("data-logo-src", "Logo image URL"),
		map[string]any{"type": "text", "name": "data-logo-alt", "label": "Logo alt text"},
		map[string]any{
			"type":  "select",
			"name":  "data-variant",
			"label": "Variant",
			"options": []any{
				map[string]any{"id": "light", "label": "Light"},
				map[string]any{"id": "dark", "label": "Dark"},
				map[string]any{"id": "kds", "label": "KDS (fixed header)"},
			},
		},
		map[string]any{"type": "p_website.nav-links", "name": "data-nav-links", "label": "Navigation links", "changeProp": 0},
	}
}

func sectionBgTrait() map[string]any {
	return map[string]any{
		"type":  "select",
		"name":  "data-section-bg",
		"label": "Background",
		"options": []any{
			map[string]any{"id": "base", "label": "Default (theme)"},
			map[string]any{"id": "base-100", "label": "Surface"},
			map[string]any{"id": "base-200", "label": "Muted"},
			map[string]any{"id": "primary", "label": "Primary"},
			map[string]any{"id": "neutral", "label": "Neutral"},
		},
	}
}

func headerStyleTrait() map[string]any {
	return map[string]any{
		"type":  "select",
		"name":  "data-header-style",
		"label": "Style",
		"options": []any{
			map[string]any{"id": "default", "label": "Default"},
			map[string]any{"id": "tight", "label": "Tight"},
		},
	}
}

func showMediaTrait() map[string]any {
	return map[string]any{"type": "checkbox", "name": "data-show-media", "label": "Show background image"}
}

func showButtonTrait() map[string]any {
	return map[string]any{"type": "checkbox", "name": "data-show-button", "label": "Show button"}
}

func alignTrait() map[string]any {
	return map[string]any{
		"type":  "select",
		"name":  "data-align",
		"label": "Alignment",
		"options": []any{
			map[string]any{"id": "center", "label": "Center"},
			map[string]any{"id": "left", "label": "Left"},
		},
	}
}

const accordionScript = `
var root = this;
root.addEventListener('click', function (ev) {
  var btn = ev.target.closest('.gjs-accordion-trigger');
  if (!btn || !root.contains(btn)) return;
  var item = btn.closest('.gjs-accordion-item');
  if (!item) return;
  var panel = item.querySelector('.gjs-accordion-panel');
  if (!panel) return;
  var open = !panel.hasAttribute('hidden');
  root.querySelectorAll('.gjs-accordion-panel').forEach(function (p) { p.setAttribute('hidden', ''); });
  if (!open) panel.removeAttribute('hidden');
});
`

const dropdownScript = `
var root = this;
var trigger = root.querySelector('.gjs-dropdown-trigger');
var menu = root.querySelector('.gjs-dropdown-menu');
if (trigger && menu) {
  trigger.addEventListener('click', function () {
    if (menu.hasAttribute('hidden')) menu.removeAttribute('hidden');
    else menu.setAttribute('hidden', '');
  });
}
`

const sliderScript = `
var root = this;
var slides = Array.prototype.slice.call(root.querySelectorAll('.gjs-slider-slide'));
var idx = Math.max(0, slides.findIndex(function (s) { return s.classList.contains('is-active'); }));
function show(i) {
  if (!slides.length) return;
  idx = (i + slides.length) % slides.length;
  slides.forEach(function (s, n) {
    if (n === idx) { s.classList.add('is-active'); s.removeAttribute('hidden'); }
    else { s.classList.remove('is-active'); s.setAttribute('hidden', ''); }
  });
}
show(idx < 0 ? 0 : idx);
var prev = root.querySelector('.gjs-slider-prev');
var next = root.querySelector('.gjs-slider-next');
if (prev) prev.addEventListener('click', function () { show(idx - 1); });
if (next) next.addEventListener('click', function () { show(idx + 1); });
`

const tabsScript = `
var root = this;
var tabs = Array.prototype.slice.call(root.querySelectorAll('.gjs-tab'));
var panels = Array.prototype.slice.call(root.querySelectorAll('.gjs-tab-panel'));
function activate(i) {
  tabs.forEach(function (t, n) { t.classList.toggle('is-active', n === i); });
  panels.forEach(function (p, n) {
    if (n === i) { p.classList.add('is-active'); p.removeAttribute('hidden'); }
    else { p.classList.remove('is-active'); p.setAttribute('hidden', ''); }
  });
}
tabs.forEach(function (tab, i) {
  tab.addEventListener('click', function () { activate(i); });
});
`

const pluginCatalogScript = `
var root = this;
var items = Array.prototype.slice.call(root.querySelectorAll('.gjs-plugin-catalog-item'));
var panels = Array.prototype.slice.call(root.querySelectorAll('.gjs-plugin-catalog-panel'));
var scroller = root.querySelector('.gjs-plugin-catalog-detail');
var list = root.querySelector('.gjs-plugin-catalog-list');
var lock = 0;
function panelFor(item, i) {
  var id = item.getAttribute('data-plugin');
  if (id) {
    for (var n = 0; n < panels.length; n++) {
      if (panels[n].getAttribute('data-plugin') === id) return panels[n];
    }
  }
  return panels[i] || null;
}
function itemIndexFor(panel) {
  var id = panel && panel.getAttribute('data-plugin');
  if (id) {
    for (var n = 0; n < items.length; n++) {
      if (items[n].getAttribute('data-plugin') === id) return n;
    }
  }
  return -1;
}
function scrollChild(container, el) {
  if (!container || !el) return;
  var next = el.getBoundingClientRect().top - container.getBoundingClientRect().top + container.scrollTop;
  container.scrollTop = next;
}
function mark(i) {
  var chosen = items[i];
  if (!chosen) return null;
  items.forEach(function (t, n) {
    var on = n === i;
    t.classList.toggle('is-active', on);
    t.setAttribute('aria-selected', on ? 'true' : 'false');
  });
  var shown = panelFor(chosen, i);
  panels.forEach(function (p) {
    p.classList.toggle('is-active', p === shown);
    p.removeAttribute('hidden');
  });
  return shown;
}
function activate(i) {
  var shown = mark(i);
  lock += 1;
  scrollChild(scroller, shown);
  window.setTimeout(function () { lock = Math.max(0, lock - 1); }, 50);
}
function syncFromScroll() {
  if (lock || !scroller || !panels.length) return;
  var origin = scroller.getBoundingClientRect().top + 12;
  var best = 0;
  var bestDist = Infinity;
  panels.forEach(function (p, n) {
    var dist = Math.abs(p.getBoundingClientRect().top - origin);
    if (dist < bestDist) {
      bestDist = dist;
      best = n;
    }
  });
  var idx = itemIndexFor(panels[best]);
  if (idx < 0) return;
  mark(idx);
  var chosen = items[idx];
  if (!list || !chosen) return;
  var cr = chosen.getBoundingClientRect();
  var lr = list.getBoundingClientRect();
  if (cr.top < lr.top || cr.bottom > lr.bottom) scrollChild(list, chosen);
}
items.forEach(function (item, i) {
  item.addEventListener('click', function () { activate(i); });
});
if (scroller) scroller.addEventListener('scroll', syncFromScroll, { passive: true });
`

const toggleableScript = `
var root = this;
var trigger = root.querySelector('.gjs-toggleable-trigger');
var panel = root.querySelector('.gjs-toggleable-panel');
if (trigger && panel) {
  trigger.addEventListener('click', function () {
    if (panel.hasAttribute('hidden')) panel.removeAttribute('hidden');
    else panel.setAttribute('hidden', '');
  });
}
`

const numberCounterScript = `
var root = this;
var target = parseFloat(root.getAttribute('data-value') || '0') || 0;
var duration = parseInt(root.getAttribute('data-duration') || '1500', 10) || 1500;
var suffix = root.getAttribute('data-suffix') || '';
var el = root.querySelector('.gjs-number-counter-value');
if (!el) return;
var start = null;
function frame(ts) {
  if (start === null) start = ts;
  var p = Math.min(1, (ts - start) / duration);
  el.textContent = Math.round(target * p) + suffix;
  if (p < 1) requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
`

const barCounterScript = `
var root = this;
var target = parseFloat(root.getAttribute('data-value') || '0') || 0;
var duration = parseInt(root.getAttribute('data-duration') || '1200', 10) || 1200;
var suffix = root.getAttribute('data-suffix') || '';
var fill = root.querySelector('.gjs-bar-counter-fill');
var valueEl = root.querySelector('.gjs-bar-counter-value');
var start = null;
function frame(ts) {
  if (start === null) start = ts;
  var p = Math.min(1, (ts - start) / duration);
  var v = Math.round(target * p);
  if (fill) fill.style.width = v + '%';
  if (valueEl) valueEl.textContent = v + suffix;
  if (p < 1) requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
`

const circleCounterScript = `
var root = this;
var target = parseFloat(root.getAttribute('data-value') || '0') || 0;
var duration = parseInt(root.getAttribute('data-duration') || '1200', 10) || 1200;
var suffix = root.getAttribute('data-suffix') || '';
var fg = root.querySelector('.gjs-circle-counter-fg');
var valueEl = root.querySelector('.gjs-circle-counter-value');
var start = null;
function frame(ts) {
  if (start === null) start = ts;
  var p = Math.min(1, (ts - start) / duration);
  var v = Math.round(target * p);
  if (fg) fg.setAttribute('stroke-dasharray', v + ', 100');
  if (valueEl) valueEl.textContent = v + suffix;
  if (p < 1) requestAnimationFrame(frame);
}
requestAnimationFrame(frame);
`

const countdownScript = `
var root = this;
var targetAttr = root.getAttribute('data-target');
var target = targetAttr ? new Date(targetAttr).getTime() : (Date.now() + 7 * 24 * 60 * 60 * 1000);
var daysEl = root.querySelector('.gjs-countdown-days');
var hoursEl = root.querySelector('.gjs-countdown-hours');
var minsEl = root.querySelector('.gjs-countdown-mins');
var secsEl = root.querySelector('.gjs-countdown-secs');
function pad(n) { return (n < 10 ? '0' : '') + n; }
function tick() {
  var diff = Math.max(0, target - Date.now());
  var s = Math.floor(diff / 1000);
  var days = Math.floor(s / 86400); s -= days * 86400;
  var hours = Math.floor(s / 3600); s -= hours * 3600;
  var mins = Math.floor(s / 60); s -= mins * 60;
  if (daysEl) daysEl.textContent = pad(days);
  if (hoursEl) hoursEl.textContent = pad(hours);
  if (minsEl) minsEl.textContent = pad(mins);
  if (secsEl) secsEl.textContent = pad(s);
}
tick();
setInterval(tick, 1000);
`

const headingInit = `
this.on('change:attributes:data-level', function () {
  var level = this.getAttributes()['data-level'] || '2';
  var tag = 'h' + level;
  if (this.get('tagName') !== tag) this.set('tagName', tag);
});
`

const heroModelInit = `
var applyHero = function () {
  var attrs = this.getAttributes() || {};
  var showMedia = attrs['data-show-media'] === 'true' || attrs['data-show-media'] === true;
  var showButton = attrs['data-show-button'] === 'true' || attrs['data-show-button'] === true;
  var media = this.find('[data-gjs-type="p_website.hero-media"]')[0]
    || this.find('.gjs-hero-media')[0];
  var button = this.find('.gjs-hero-button')[0]
    || this.find('.gjs-button')[0];
  if (media) {
    if (showMedia) media.removeClass('hidden');
    else media.addClass('hidden');
  }
  if (button) {
    if (showButton) button.removeClass('hidden');
    else button.addClass('hidden');
  }
};
this.on('change:attributes:data-show-media change:attributes:data-show-button', applyHero);
applyHero.call(this);
`

const ctaModelInit = `
var applyCta = function () {
  var attrs = this.getAttributes() || {};
  var showButton = attrs['data-show-button'] === 'true' || attrs['data-show-button'] === true;
  var button = this.find('.gjs-cta-button')[0]
    || this.find('.gjs-button')[0];
  if (button) {
    if (showButton) button.removeClass('hidden');
    else button.addClass('hidden');
  }
};
this.on('change:attributes:data-show-button', applyCta);
applyCta.call(this);
`

const sectionModelInit = `
var applySectionBg = function () {
  var attrs = this.getAttributes() || {};
  var bg = attrs['data-section-bg'] || 'base';
  var cls = this.getClasses() || [];
  cls = cls.filter(function (c) {
    return c.indexOf('bg-base-') !== 0 && c.indexOf('bg-primary') !== 0 && c.indexOf('bg-neutral') !== 0;
  });
  if (bg === 'base-200') cls.push('bg-base-200');
  else if (bg === 'primary') cls.push('bg-primary', 'text-primary-content');
  else if (bg === 'neutral') cls.push('bg-neutral', 'text-neutral-content');
  else if (bg === 'base-100') cls.push('bg-base-100');
  if (cls.indexOf('section') < 0) cls.push('section');
  this.setClass(cls);
};
this.on('change:attributes:data-section-bg', applySectionBg);
applySectionBg.call(this);
`

const sectionHeaderInit = `
var applySectionHeader = function () {
  var attrs = this.getAttributes() || {};
  var align = attrs['data-align'] || 'center';
  var style = attrs['data-header-style'] || 'default';
  var cls = this.getClasses() || [];
  cls = cls.filter(function (c) {
    return c !== 'text-center' && c !== 'text-left' && c !== 'section-header--tight';
  });
  cls.push(align === 'left' ? 'text-left' : 'text-center');
  if (style === 'tight') cls.push('section-header--tight');
  if (cls.indexOf('section-header') < 0) cls.push('section-header');
  this.setClass(cls);
  var lead = this.find('.gjs-section-header-lead')[0];
  if (lead) {
    var text = (lead.get('content') || '').trim();
    if (!text) lead.addClass('hidden');
    else lead.removeClass('hidden');
  }
};
this.on('change:attributes:data-align change:attributes:data-header-style', applySectionHeader);
this.on('change:content', applySectionHeader);
applySectionHeader.call(this);
`

const navbarVariantInit = `
var applyNavbarVariant = function () {
  var attrs = this.getAttributes() || {};
  var variant = attrs['data-variant'] || 'light';
  var cls = this.getClasses() || [];
  cls = cls.filter(function (c) {
    return c !== 'bg-base-100' && c !== 'bg-neutral' && c !== 'text-neutral-content'
      && c !== 'border-base-200' && c !== 'border-neutral';
  });
  if (variant === 'kds') {
    if (cls.indexOf('site-header') < 0) cls.push('site-header');
  } else if (variant === 'dark') {
    cls.push('bg-neutral', 'text-neutral-content', 'border-neutral');
  } else {
    cls.push('bg-base-100', 'border-base-200');
  }
  this.setClass(cls);
};
this.on('change:attributes:data-variant', applyNavbarVariant);
applyNavbarVariant.call(this);
`

const expandSectionScript = `
var root = this;
if (root.dataset.kdsExpandBound) return;
root.dataset.kdsExpandBound = 'true';
var reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
var canHover = window.matchMedia('(hover: hover) and (pointer: fine)').matches;
function setBodyOpen(body, open) {
  if (!body) return;
  body.style.height = open ? 'auto' : '0px';
  body.style.opacity = open ? '1' : '0';
}
function syncToggle(section, open) {
  var toggle = section.querySelector('.expand-toggle');
  if (!toggle) return;
  toggle.setAttribute('aria-expanded', open ? 'true' : 'false');
}
function animateOpen(section) {
  if (section._expandOpen) return;
  section._expandOpen = true;
  var body = section.querySelector('.expand-body');
  section.classList.add('is-open');
  syncToggle(section, true);
  if (!body) return;
  if (reduceMotion) { setBodyOpen(body, true); return; }
  var start = body.getBoundingClientRect().height;
  body.style.height = start + 'px';
  body.style.opacity = start > 1 ? getComputedStyle(body).opacity : '0';
  body.offsetHeight;
  body.style.height = body.scrollHeight + 'px';
  body.style.opacity = '1';
  body.addEventListener('transitionend', function onEnd(e) {
    if (e.propertyName !== 'height') return;
    if (section._expandOpen) body.style.height = 'auto';
    body.removeEventListener('transitionend', onEnd);
  });
}
function animateClose(section) {
  if (!section._expandOpen) return;
  section._expandOpen = false;
  var body = section.querySelector('.expand-body');
  section.classList.remove('is-open');
  syncToggle(section, false);
  if (!body) return;
  if (reduceMotion) { setBodyOpen(body, false); return; }
  var start = body.getBoundingClientRect().height || body.scrollHeight;
  body.style.height = start + 'px';
  body.offsetHeight;
  body.style.height = '0px';
  body.style.opacity = '0';
}
var header = root.querySelector('.expand-header');
var body = root.querySelector('.expand-body');
if (header && body) {
  root._expandOpen = root.classList.contains('is-open');
  if (!root._expandOpen) setBodyOpen(body, false);
  syncToggle(root, root._expandOpen);
  header.addEventListener('click', function () {
    if (canHover) return;
    if (root._expandOpen) animateClose(root);
    else animateOpen(root);
  });
  if (canHover) {
    root.addEventListener('mouseenter', function () { animateOpen(root); });
    root.addEventListener('mouseleave', function () { animateClose(root); });
  }
}
`

const expandSectionInit = `
this.on('change:attributes:data-bg-src', function () {
  var src = (this.getAttributes() || {})['data-bg-src'] || '';
  var img = this.find('.gjs-expand-section-bg')[0] || this.find('.expand-section-bg img')[0];
  if (img && src) img.addAttributes({ src: src }, { silent: true });
});
`

const navbarLogoInit = `
var findNavbarParent = function (cmp) {
  if (cmp && typeof cmp.closestType === 'function') {
    var byType = cmp.closestType('p_website.navbar');
    if (byType) return byType;
  }
  var parent = cmp.collection && cmp.collection.parent;
  while (parent) {
    if (parent.get('type') === 'p_website.navbar') return parent;
    parent = parent.collection && parent.collection.parent;
  }
  return null;
};
var syncFromNavbar = function () {
  var nav = findNavbarParent(this);
  if (!nav || nav._renderingNavbar) return;
  var attrs = nav.getAttributes() || {};
  var logo = attrs['data-logo-src'] || '';
  var alt = attrs['data-logo-alt'] || 'Logo';
  if (!logo) return;
  var silent = { silent: true };
  var selfAttr = this.getAttributes() || {};
  if (this.get('tagName') !== 'img') this.set('tagName', 'img', silent);
  if (selfAttr.src !== logo || selfAttr.alt !== alt) {
    this.addAttributes({ src: logo, alt: alt }, silent);
  }
  if (this.getStyle && this.getStyle('display') === 'none') {
    this.removeStyle('display', silent);
  }
};
syncFromNavbar();
`

const navbarScript = `
var root = this;
var decodeAttr = function (raw) {
  return String(raw == null ? '' : raw)
    .replace(/&quot;/g, '"')
    .replace(/&#34;/g, '"')
    .replace(/&apos;/g, "'")
    .replace(/&#39;/g, "'")
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&amp;/g, '&');
};
var logo = decodeAttr(root.getAttribute('data-logo-src') || '');
var alt = decodeAttr(root.getAttribute('data-logo-alt') || '') || 'Logo';
if (logo) {
  var img = root.querySelector('.gjs-navbar-logo');
  if (img) {
    if (img.tagName !== 'IMG') {
      var replacement = document.createElement('img');
      replacement.className = img.className;
      img.replaceWith(replacement);
      img = replacement;
    }
    img.setAttribute('src', logo);
    img.setAttribute('alt', alt);
    img.style.display = '';
  }
}
(function syncNavLinks() {
  var raw = root.getAttribute('data-nav-links');
  if (!raw) return;
  var links = [];
  try {
    var parsed = JSON.parse(decodeAttr(raw));
    if (Array.isArray(parsed)) links = parsed;
  } catch (e) {
    return;
  }
  var esc = function (s) {
    return String(s || '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/"/g, '&quot;');
  };
  var html = links
    .filter(function (l) { return l && (l.title || l.path); })
    .map(function (l) {
      return '<li><a class="nav-link" href="' + esc(l.path || '#') + '">' + esc(l.title || '') + '</a></li>';
    })
    .join('');
  var desktop = root.querySelector('.gjs-navbar-links');
  var mobile = root.querySelector('.gjs-navbar-mobile-links');
  if (desktop) desktop.innerHTML = html;
  if (mobile) mobile.innerHTML = html;
})();
(function initMobileNav() {
  var toggleBtn = root.querySelector('.mobile-nav-toggle');
  var navMenu = root.querySelector('.gjs-navbar-links');
  if (!toggleBtn || !navMenu || toggleBtn.dataset.bound) return;
  toggleBtn.dataset.bound = 'true';
  toggleBtn.addEventListener('click', function (e) {
    e.stopPropagation();
    var open = !navMenu.classList.contains('open');
    navMenu.classList.toggle('open', open);
    toggleBtn.classList.toggle('open', open);
    toggleBtn.setAttribute('aria-expanded', String(open));
  });
  document.addEventListener('click', function (e) {
    if (!navMenu.contains(e.target) && !toggleBtn.contains(e.target)) {
      navMenu.classList.remove('open');
      toggleBtn.classList.remove('open');
      toggleBtn.setAttribute('aria-expanded', 'false');
    }
  });
  navMenu.querySelectorAll('a').forEach(function (link) {
    link.addEventListener('click', function () {
      navMenu.classList.remove('open');
      toggleBtn.classList.remove('open');
      toggleBtn.setAttribute('aria-expanded', 'false');
    });
  });
})();
`

const navbarModelInit = `
var decodeAttr = function (raw) {
  return String(raw == null ? '' : raw)
    .replace(/&quot;/g, '"')
    .replace(/&#34;/g, '"')
    .replace(/&apos;/g, "'")
    .replace(/&#39;/g, "'")
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&amp;/g, '&');
};
var parseLinks = function (raw) {
  try {
    var parsed = JSON.parse(decodeAttr(raw || '[]'));
    return Array.isArray(parsed) ? parsed : [];
  } catch (e) {
    return [];
  }
};
var esc = function (s) {
  return String(s || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/"/g, '&quot;');
};
var linkRow = function (title, path) {
  return '<li><a class="nav-link" href="' + esc(path || '#') + '">' + esc(title || '') + '</a></li>';
};
var findLogoComp = function (comp) {
  var found = null;
  comp.components().each(function (child) {
    if (found) return;
    var type = (child.get('attributes') || {})['data-gjs-type'];
    var classes = child.getClasses() || [];
    if (type === 'p_website.navbar-logo' || classes.indexOf('gjs-navbar-logo') >= 0) {
      found = child;
      return;
    }
    found = findLogoComp(child);
  });
  return found;
};
var setLinksHtml = function (comp, className, html) {
  var targets = (comp.find && comp.find('.' + className)) || [];
  for (var i = 0; i < targets.length; i++) {
    var target = targets[i];
    if (!target || typeof target.components !== 'function') continue;
    var current = '';
    try {
      current = target.components().map(function (c) { return c.toHTML(); }).join('');
    } catch (e) {
      current = '';
    }
    if (current === html) continue;
    target.components(html);
  }
};
this.renderNavbar = function () {
  if (this._renderingNavbar) return;
  this._renderingNavbar = true;
  try {
    var silent = { silent: true };
    var attrs = this.getAttributes() || {};
    var links = parseLinks(attrs['data-nav-links']);
    var logo = decodeAttr(attrs['data-logo-src'] || '');
    var alt = decodeAttr(attrs['data-logo-alt'] || '') || 'Logo';
    var el = this.getEl();
    var logoComp = findLogoComp(this);
    if (logoComp) {
      if (logoComp.get('tagName') !== 'img') {
        logoComp.set('tagName', 'img', silent);
      }
      var logoAttr = logoComp.getAttributes() || {};
      if (logo) {
        if (logoAttr.src !== logo || logoAttr.alt !== alt) {
          logoComp.addAttributes({ src: logo, alt: alt }, silent);
        }
        if (logoComp.getStyle && logoComp.getStyle('display') === 'none') {
          logoComp.removeStyle('display', silent);
        }
      } else {
        if (logoAttr.src) {
          logoComp.removeAttributes('src', silent);
        }
        if (!logoComp.getStyle || logoComp.getStyle('display') !== 'none') {
          logoComp.addStyle({ display: 'none' }, silent);
        }
      }
    }
    if (attrs['data-logo-display'] || attrs['data-logo-vnode-id']) {
      this.removeAttributes(['data-logo-display', 'data-logo-vnode-id'], silent);
    }
    var html = links
      .filter(function (l) { return l && (l.title || l.path); })
      .map(function (l) { return linkRow(l.title, l.path); })
      .join('');
    setLinksHtml(this, 'gjs-navbar-links', html);
    setLinksHtml(this, 'gjs-navbar-mobile-links', html);
    if (!el) return;
    var img = el.querySelector('.gjs-navbar-logo');
    if (img) {
      if (img.tagName !== 'IMG') {
        var replacement = document.createElement('img');
        replacement.className = img.className;
        img.replaceWith(replacement);
        img = replacement;
      }
      if (logo) {
        if (img.getAttribute('src') !== logo) img.setAttribute('src', logo);
        if (img.getAttribute('alt') !== alt) img.setAttribute('alt', alt);
        if (img.style.display === 'none') img.style.display = '';
      } else {
        if (img.hasAttribute('src')) img.removeAttribute('src');
        img.style.display = 'none';
      }
    }
  } finally {
    this._renderingNavbar = false;
  }
};
this.on('change:attributes', function (_model, _value, opts) {
  if (this._renderingNavbar) return;
  if (opts && opts.silent) return;
  this.renderNavbar();
});
this.renderNavbar();
var navbarSelf = this;
setTimeout(function () { navbarSelf.renderNavbar(); }, 0);
`

const navLinksCreateInput = `
var root = document.createElement('div');
root.className = 'gjs-nav-links-trait';
root.style.cssText = 'display:flex;flex-direction:column;gap:8px;width:100%';
var label = document.createElement('div');
label.textContent = 'Navigation links';
label.style.cssText = 'font-size:11px;font-weight:600;opacity:0.85';
var rows = document.createElement('div');
rows.className = 'gjs-nav-links-rows';
rows.style.cssText = 'display:flex;flex-direction:column;gap:6px;width:100%';
var addBtn = document.createElement('button');
addBtn.type = 'button';
addBtn.className = 'gjs-nav-links-add';
addBtn.textContent = 'Add link';
addBtn.style.cssText =
  'width:100%;padding:6px 8px;border:1px solid rgba(255,255,255,0.25);border-radius:4px;background:transparent;color:inherit;cursor:pointer;font-size:12px';
function styleField(el) {
  el.style.flex = '1';
  el.style.minWidth = '0';
  el.style.padding = '4px 6px';
  el.style.border = '1px solid rgba(255,255,255,0.2)';
  el.style.borderRadius = '4px';
  el.style.background = 'rgba(0,0,0,0.2)';
  el.style.color = 'inherit';
  el.style.fontSize = '12px';
}
function appendRow(title, path) {
  var row = document.createElement('div');
  row.className = 'gjs-nav-links-row';
  row.style.cssText = 'display:flex;gap:4px;align-items:center;width:100%';
  var titleEl = document.createElement('input');
  titleEl.type = 'text';
  titleEl.className = 'gjs-nav-links-title';
  titleEl.placeholder = 'Title';
  styleField(titleEl);
  var pathEl = document.createElement('input');
  pathEl.type = 'text';
  pathEl.className = 'gjs-nav-links-path';
  pathEl.placeholder = '/path';
  styleField(pathEl);
  var removeBtn = document.createElement('button');
  removeBtn.type = 'button';
  removeBtn.className = 'gjs-nav-links-remove';
  removeBtn.setAttribute('aria-label', 'Remove link');
  removeBtn.textContent = '\u2715';
  removeBtn.style.cssText =
    'flex-shrink:0;width:28px;height:28px;padding:0;border:0;background:transparent;color:inherit;cursor:pointer;opacity:0.75';
  titleEl.value = title || '';
  pathEl.value = path || '';
  row.appendChild(titleEl);
  row.appendChild(pathEl);
  row.appendChild(removeBtn);
  rows.appendChild(row);
}
addBtn.addEventListener('click', function (e) {
  e.preventDefault();
  appendRow('', '/');
});
root.appendChild(label);
root.appendChild(rows);
root.appendChild(addBtn);
root.__larivAppendRow = appendRow;
root.__larivRows = rows;
return root;
`

const navLinksOnEvent = `
if (!elInput) return;
if (event && event.type === 'click') {
  var addBtn = event.target && event.target.closest('.gjs-nav-links-add');
  if (addBtn && elInput.__larivAppendRow) {
    elInput.__larivAppendRow('', '/');
  }
  var removeBtn = event.target && event.target.closest('.gjs-nav-links-remove');
  if (removeBtn) {
    var row = removeBtn.closest('.gjs-nav-links-row');
    if (row) row.remove();
  }
}
var rowEls = elInput.querySelectorAll('.gjs-nav-links-row');
var links = [];
for (var i = 0; i < rowEls.length; i++) {
  var row = rowEls[i];
  var titleEl = row.querySelector('.gjs-nav-links-title');
  var pathEl = row.querySelector('.gjs-nav-links-path');
  var title = (titleEl && titleEl.value ? titleEl.value : '').trim();
  var path = (pathEl && pathEl.value ? pathEl.value : '').trim();
  if (title || path) {
    links.push({ title: title || 'Link', path: path || '#' });
  }
}
component.addAttributes({ 'data-nav-links': JSON.stringify(links) });
`

const navLinksOnUpdate = `
if (!elInput || !elInput.__larivRows || !elInput.__larivAppendRow) return;
var rows = elInput.__larivRows;
rows.innerHTML = '';
var attrs = component.getAttributes() || {};
var links = [];
try {
  var raw = attrs['data-nav-links'] || '[]';
  raw = String(raw)
    .replace(/&quot;/g, '"')
    .replace(/&#34;/g, '"')
    .replace(/&amp;/g, '&');
  var parsed = JSON.parse(raw);
  if (Array.isArray(parsed)) links = parsed;
} catch (e) {
  links = [];
}
if (links.length === 0) {
  elInput.__larivAppendRow('Home', '/');
  elInput.__larivAppendRow('About', '/about');
} else {
  for (var i = 0; i < links.length; i++) {
    var l = links[i] || {};
    elInput.__larivAppendRow(l.title || '', l.path || '/');
  }
}
`

const videoScript = `
var el = this;
if (!el || !el.tagName || el.tagName.toLowerCase() !== 'video') return;
if (el.dataset.larivVideoBound) return;
el.dataset.larivVideoBound = 'true';
function landscapeSrc() {
  return (el.getAttribute('data-src-landscape') || el.getAttribute('src') || '').trim();
}
function portraitSrc() {
  return (el.getAttribute('data-src-portrait') || '').trim();
}
function pickSrc() {
  var portrait = portraitSrc();
  if (portrait && window.matchMedia('(orientation: portrait)').matches) return portrait;
  return landscapeSrc();
}
function apply() {
  if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
    el.pause();
    el.removeAttribute('autoplay');
    return;
  }
  var next = pickSrc();
  if (!next) return;
  if ((el.getAttribute('src') || '') === next) {
    var same = el.play();
    if (same && same.catch) same.catch(function () {});
    return;
  }
  el.setAttribute('src', next);
  el.load();
  var play = el.play();
  if (play && play.catch) play.catch(function () {});
}
apply();
if (window.matchMedia) {
  var mq = window.matchMedia('(orientation: portrait)');
  if (mq.addEventListener) mq.addEventListener('change', apply);
  else if (mq.addListener) mq.addListener(apply);
}
`

const dotLottieOnRender = `
var doc = (this.el && this.el.ownerDocument) || document;
if (window.__larivEnsureDotLottie) {
  window.__larivEnsureDotLottie(doc);
}
`

const srcURLCreateInput = `
const el = document.createElement('input');
el.type = 'url';
el.placeholder = (trait && trait.get && trait.get('placeholder')) || 'https://…';
el.style.width = '100%';
return el;
`

const srcURLOnEvent = `
const name = (trait && trait.get && trait.get('name')) || 'src';
const value = elInput && elInput.value != null ? elInput.value : '';
if (trait && trait.get && trait.get('changeProp')) {
  component.set(name, value);
} else {
  const attrs = {};
  attrs[name] = value;
  component.addAttributes(attrs);
}
`

const srcURLOnUpdate = `
const name = (trait && trait.get && trait.get('name')) || 'src';
let value = '';
if (trait && trait.get && trait.get('changeProp')) {
  value = component.get(name) || '';
} else {
  const attrs = component.getAttributes() || {};
  value = attrs[name] || '';
}
if (elInput) elInput.value = value;
`

// SeedDefaults populates the built-in GrapesJS blocks, components, traits, and themes onto app.
func SeedDefaults(app *core.App) error {
	blockSpecs := []struct {
		id, label, category, asset string
	}{
		{"p_website.section", "Section", "Layout", "grapesjs_blocks/section.html"},
		{"p_website.row-2", "2 Columns", "Layout", "grapesjs_blocks/2-columns.html"},
		{"p_website.row-3", "3 Columns", "Layout", "grapesjs_blocks/3-columns.html"},
		{"p_website.card", "Card", "Layout", "grapesjs_blocks/card.html"},
		{"p_website.accordion", "Accordion", "Interactive", "grapesjs_components/accordion.html"},
		{"p_website.blurb", "Blurb", "Basic", "grapesjs_components/blurb.html"},
		{"p_website.button", "Button", "Basic", "grapesjs_components/button.html"},
		{"p_website.contact-detail", "Contact detail", "Basic", "grapesjs_components/contact-detail.html"},
		{"p_website.cta", "CTA", "Basic", "grapesjs_components/cta.html"},
		{"p_website.code", "Code", "Basic", "grapesjs_components/code.html"},
		{"p_website.expand-section", "Expand section", "Layout", "grapesjs_components/expand-section.html"},
		{"p_website.feature-card", "Feature card", "Basic", "grapesjs_components/feature-card.html"},
		{"p_website.divider", "Divider", "Basic", "grapesjs_components/divider.html"},
		{"p_website.dropdown", "Dropdown", "Interactive", "grapesjs_components/dropdown.html"},
		{"p_website.gallery", "Gallery", "Media", "grapesjs_components/gallery.html"},
		{"p_website.heading", "Heading", "Basic", "grapesjs_components/heading.html"},
		{"p_website.hero", "Hero", "Layout", "grapesjs_components/hero.html"},
		{"p_website.navbar", "Navbar", "Layout", "grapesjs_components/navbar.html"},
		{"p_website.icon", "Icon", "Media", "grapesjs_components/icon.html"},
		{"p_website.icon-list", "Icon list", "Basic", "grapesjs_components/icon-list.html"},
		{"p_website.image", "Image", "Media", "grapesjs_components/image.html"},
		{"p_website.video", "Video", "Media", "grapesjs_components/video.html"},
		{"p_website.link", "Link", "Basic", "grapesjs_components/link.html"},
		{"p_website.dotlottie", "DotLottie", "Media", "grapesjs_components/dotlottie.html"},
		{"p_website.person", "Person", "Basic", "grapesjs_components/person.html"},
		{"p_website.pricing-tables", "Pricing tables", "Basic", "grapesjs_components/pricing-tables.html"},
		{"p_website.section-header", "Section header", "Basic", "grapesjs_components/section-header.html"},
		{"p_website.slider", "Slider", "Interactive", "grapesjs_components/slider.html"},
		{"p_website.tabs", "Tabs", "Interactive", "grapesjs_components/tabs.html"},
		{"p_website.plugin-catalog", "Plugin catalog", "Interactive", "grapesjs_components/plugin-catalog.html"},
		{"p_website.testimonial", "Testimonial", "Basic", "grapesjs_components/testimonial.html"},
		{"p_website.toggleable", "Toggleable", "Interactive", "grapesjs_components/toggleable.html"},
		{"p_website.text", "Text", "Basic", "grapesjs_components/text.html"},
		{"p_website.bar-counter", "Bar counter", "Counters", "grapesjs_components/bar-counter.html"},
		{"p_website.circle-counter", "Circle counter", "Counters", "grapesjs_components/circle-counter.html"},
		{"p_website.countdown-counter", "Countdown", "Counters", "grapesjs_components/countdown-counter.html"},
		{"p_website.number-counter", "Number counter", "Counters", "grapesjs_components/number-counter.html"},
	}
	for _, spec := range blockSpecs {
		htmlStr, err := mustAssetString(spec.asset)
		if err != nil {
			return err
		}
		RegisterBlock(app, spec.id, HTMLBlock(spec.label, spec.category, htmlStr))
	}

	components := []struct {
		id   string
		comp Component
	}{
		{
			id: "p_website.lariv-region",
			comp: componentEntry("p_website.lariv-region", map[string]any{
				"defaults": map[string]any{
					"tagName":       "div",
					"editable":      false,
					"selectable":    false,
					"draggable":     false,
					"droppable":     false,
					"highlightable": false,
					"hoverable":     false,
					"copyable":      false,
					"removable":     false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.lariv-region",
						"class":         "lariv-region-locked",
					},
				},
			}, nil),
		},
		{
			id: "p_website.lariv-content",
			comp: componentEntry("p_website.lariv-content", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"droppable": true,
					"attributes": map[string]any{
						"data-gjs-type":     "p_website.lariv-content",
						"data-lariv-region": "content",
					},
				},
			}, nil),
		},
		{
			id: "p_website.section",
			comp: componentEntry("p_website.section", map[string]any{
				"defaults": map[string]any{
					"tagName":   "section",
					"droppable": false,
					"attributes": map[string]any{
						"data-gjs-type":   "p_website.section",
						"class":           "gjs-section section",
						"data-section-bg": "base",
					},
					"traits": []any{idTrait(), sectionBgTrait()},
				},
				"init": sectionModelInit,
			}, nil),
		},
		{
			id: "p_website.row-2",
			comp: componentEntry("p_website.row-2", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"droppable": ".gjs-cell",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.row-2",
						"class":         "gjs-row grid grid-cols-1 md:grid-cols-2 gap-6 w-full items-stretch",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.row-3",
			comp: componentEntry("p_website.row-3", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"droppable": ".gjs-cell",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.row-3",
						"class":         "gjs-row feature-grid",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.card",
			comp: componentEntry("p_website.card", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.card",
						"class":         "gjs-card card bg-base-100 shadow-md border border-base-200 w-full h-full",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.accordion",
			comp: componentEntry("p_website.accordion", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"droppable": false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.accordion",
						"class":         "gjs-accordion join join-vertical w-full bg-base-100 border border-base-200 rounded-box shadow-sm",
					},
					"traits": []any{idTrait()},
					"script": accordionScript,
				},
			}, nil),
		},
		{
			id: "p_website.blurb",
			comp: componentEntry("p_website.blurb", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.blurb",
						"class":         "gjs-blurb card bg-base-100 shadow-md border border-base-200 w-full h-full",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.button",
			comp: componentEntry("p_website.button", map[string]any{
				"defaults": map[string]any{
					"tagName":  "a",
					"editable": true,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.button",
						"class":         "gjs-button btn btn-primary",
						"href":          "#",
					},
					"traits": linkTargetTraits(),
				},
			}, nil),
		},
		{
			id: "p_website.contact-detail",
			comp: componentEntry("p_website.contact-detail", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.contact-detail",
						"class":         "gjs-contact-detail cta-row",
					},
					"traits": []any{
						idTrait(),
						map[string]any{"type": "text", "name": "href", "label": "Link URL", "changeProp": 1},
					},
				},
			}, nil),
		},
		{
			id: "p_website.cta",
			comp: componentEntry("p_website.cta", map[string]any{
				"defaults": map[string]any{
					"tagName": "section",
					"attributes": map[string]any{
						"data-gjs-type":    "p_website.cta",
						"class":            "gjs-cta section",
						"data-show-button": "false",
					},
					"traits": []any{idTrait(), showButtonTrait()},
				},
				"init": ctaModelInit,
			}, nil),
		},
		{
			id: "p_website.code",
			comp: componentEntry("p_website.code", map[string]any{
				"defaults": map[string]any{
					"tagName": "pre",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.code",
						"class":         "gjs-code mockup-code bg-neutral text-neutral-content rounded-box p-4 overflow-x-auto text-sm",
					},
					"traits": []any{
						map[string]any{"type": "text", "name": "data-language", "label": "Language"},
					},
				},
			}, nil),
		},
		{
			id: "p_website.expand-section",
			comp: componentEntry("p_website.expand-section", map[string]any{
				"defaults": map[string]any{
					"tagName":   "section",
					"droppable": false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.expand-section",
						"class":         "gjs-expand-section expand-section",
						"data-bg-src":   "https://kdstagore.com/static/laser.jpg",
					},
					"traits": []any{
						idTrait(),
						srcURLTrait("data-bg-src", "Background image"),
					},
				},
				"script": expandSectionScript,
				"init":   expandSectionInit,
			}, nil),
		},
		{
			id: "p_website.feature-card",
			comp: componentEntry("p_website.feature-card", map[string]any{
				"defaults": map[string]any{
					"tagName": "article",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.feature-card",
						"class":         "gjs-feature-card feature",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.divider",
			comp: componentEntry("p_website.divider", map[string]any{
				"defaults": map[string]any{
					"tagName":   "hr",
					"void":      true,
					"droppable": false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.divider",
						"class":         "gjs-divider divider my-8",
					},
					"traits": []any{},
				},
			}, nil),
		},
		{
			id: "p_website.dropdown",
			comp: componentEntry("p_website.dropdown", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.dropdown",
						"class":         "gjs-dropdown dropdown",
					},
					"script": dropdownScript,
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.gallery",
			comp: componentEntry("p_website.gallery", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"droppable": true,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.gallery",
						"class":         "gjs-gallery grid grid-cols-2 md:grid-cols-3 gap-4",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.heading",
			comp: Component{
				Extend:      "text",
				IsComponent: isComponentType("p_website.heading"),
				Model: map[string]any{
					"defaults": map[string]any{
						"tagName":  "h2",
						"editable": true,
						"attributes": map[string]any{
							"data-gjs-type": "p_website.heading",
							"class":         "gjs-heading text-3xl font-bold tracking-tight text-base-content",
							"data-level":    "2",
						},
						"traits": []any{
							map[string]any{
								"type":  "select",
								"name":  "data-level",
								"label": "Level",
								"options": []any{
									map[string]any{"id": "1", "label": "H1"},
									map[string]any{"id": "2", "label": "H2"},
									map[string]any{"id": "3", "label": "H3"},
									map[string]any{"id": "4", "label": "H4"},
									map[string]any{"id": "5", "label": "H5"},
									map[string]any{"id": "6", "label": "H6"},
								},
							},
						},
					},
					"init": headingInit,
				},
			},
		},
		{
			id: "p_website.hero",
			comp: componentEntry("p_website.hero", map[string]any{
				"defaults": map[string]any{
					"tagName": "section",
					"attributes": map[string]any{
						"data-gjs-type":    "p_website.hero",
						"class":            "gjs-hero hero",
						"data-show-media":  "true",
						"data-show-button": "false",
					},
					"traits": []any{idTrait(), showMediaTrait(), showButtonTrait()},
				},
				"init": heroModelInit,
			}, nil),
		},
		{
			id: "p_website.hero-media",
			comp: componentEntry("p_website.hero-media", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"removable": false,
					"draggable": false,
					"droppable": false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.hero-media",
						"class":         "gjs-hero-media hero-media",
						"aria-hidden":   "true",
					},
					"traits": []any{},
				},
			}, nil),
		},
		{
			id: "p_website.hero-inner",
			comp: componentEntry("p_website.hero-inner", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"removable": false,
					"draggable": false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.hero-inner",
						"class":         "gjs-hero-inner hero-inner",
					},
					"traits": []any{},
				},
			}, nil),
		},
		{
			id: "p_website.navbar-logo",
			comp: componentEntry("p_website.navbar-logo", map[string]any{
				"defaults": map[string]any{
					"tagName":    "img",
					"void":       true,
					"droppable":  false,
					"draggable":  false,
					"selectable": false,
					"hoverable":  false,
					"editable":   false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.navbar-logo",
						"class":         "gjs-navbar-logo h-12 w-auto max-w-[10rem] object-contain",
						"alt":           "Logo",
					},
					"traits": []any{},
				},
				"init": navbarLogoInit,
			}, nil),
		},
		{
			id: "p_website.navbar",
			comp: componentEntry("p_website.navbar", map[string]any{
				"defaults": map[string]any{
					"tagName":   "nav",
					"droppable": false,
					"attributes": map[string]any{
						"data-gjs-type":  "p_website.navbar",
						"class":          "gjs-navbar site-header",
						"data-nav-links": `[{"title":"CNC","path":"#cnc"},{"title":"Fabrication","path":"#fabrication"},{"title":"Finishing","path":"#finishing"},{"title":"Contact","path":"#contact"}]`,
						"data-logo-src":  "https://kdstagore.com/static/logo.svg",
						"data-logo-alt":  "Logo",
						"data-variant":   "kds",
					},
					"traits": navbarTraits(),
				},
				"script": navbarScript,
				"init":   navbarModelInit + "\n" + navbarVariantInit,
			}, nil),
		},
		{
			id: "p_website.icon",
			comp: componentEntry("p_website.icon", map[string]any{
				"defaults": map[string]any{
					"tagName":   "span",
					"droppable": false,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.icon",
						"class":         "gjs-icon inline-flex items-center justify-center p-3 rounded-box bg-primary/10 text-primary",
					},
					"traits": []any{
						map[string]any{"type": "text", "name": "class", "label": "CSS class"},
					},
				},
			}, nil),
		},
		{
			id: "p_website.icon-list",
			comp: componentEntry("p_website.icon-list", map[string]any{
				"defaults": map[string]any{
					"tagName":   "ul",
					"droppable": true,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.icon-list",
						"class":         "gjs-icon-list menu bg-transparent p-0 gap-1",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.image",
			comp: Component{
				Extend:      "image",
				IsComponent: isComponentType("p_website.image"),
				Model: map[string]any{
					"defaults": map[string]any{
						"attributes": map[string]any{
							"data-gjs-type": "p_website.image",
							"class":         "gjs-image rounded-box max-w-full h-auto shadow-sm",
						},
						"traits": []any{
							srcURLTrait("src", "Source"),
							map[string]any{"type": "text", "name": "alt", "label": "Alt"},
							map[string]any{"type": "text", "name": "title", "label": "Title"},
						},
					},
				},
			},
		},
		{
			id: "p_website.video",
			comp: Component{
				IsComponent: "return !!(el && el.tagName && el.tagName.toLowerCase() === 'video');",
				Model: map[string]any{
					"defaults": map[string]any{
						"tagName":   "video",
						"void":      false,
						"droppable": false,
						"attributes": map[string]any{
							"data-gjs-type":      "p_website.video",
							"class":              "gjs-video max-w-full h-auto",
							"autoplay":           "",
							"muted":              "",
							"loop":               "",
							"playsinline":        "",
							"poster":             "",
							"src":                "",
							"data-src-landscape": "",
							"data-src-portrait":  "",
						},
						"traits": []any{
							srcURLTrait("data-src-landscape", "Landscape source"),
							srcURLTrait("data-src-portrait", "Portrait source"),
							srcURLTrait("poster", "Poster"),
							map[string]any{"type": "checkbox", "name": "autoplay", "label": "Autoplay", "valueTrue": "", "valueFalse": "false"},
							map[string]any{"type": "checkbox", "name": "muted", "label": "Muted", "valueTrue": "", "valueFalse": "false"},
							map[string]any{"type": "checkbox", "name": "loop", "label": "Loop", "valueTrue": "", "valueFalse": "false"},
							map[string]any{"type": "checkbox", "name": "playsinline", "label": "Plays inline", "valueTrue": "", "valueFalse": "false"},
						},
						"script": videoScript,
					},
				},
			},
		},
		{
			id: "p_website.link",
			comp: componentEntry("p_website.link", map[string]any{
				"defaults": map[string]any{
					"tagName":  "a",
					"editable": true,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.link",
						"class":         "gjs-link link link-primary font-medium",
						"href":          "#",
					},
					"traits": linkTargetTraits(),
				},
			}, nil),
		},
		{
			id: "p_website.dotlottie",
			comp: Component{
				IsComponent: "return !!(el && el.tagName && el.tagName.toLowerCase() === 'dotlottie-wc');",
				Model: map[string]any{
					"defaults": map[string]any{
						"tagName":   "dotlottie-wc",
						"void":      false,
						"droppable": false,
						"attributes": map[string]any{
							"data-gjs-type": "p_website.dotlottie",
							"class":         "gjs-dotlottie mx-auto block",
							"src":           "https://lottie.host/4db68bbd-31f6-4cd8-84eb-189de081159a/IGmMCqhzpt.lottie",
							"autoplay":      "",
							"loop":          "",
							"style":         "width: 300px; height: 300px;",
						},
						"traits": []any{
							srcURLTrait("src", "Animation URL"),
							map[string]any{"type": "checkbox", "name": "autoplay", "label": "Autoplay", "valueTrue": "", "valueFalse": "false"},
							map[string]any{"type": "checkbox", "name": "loop", "label": "Loop", "valueTrue": "", "valueFalse": "false"},
							map[string]any{"type": "text", "name": "style", "label": "Style"},
						},
					},
				},
				View: map[string]any{
					"onRender": dotLottieOnRender,
				},
			},
		},
		{
			id: "p_website.person",
			comp: componentEntry("p_website.person", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.person",
						"class":         "gjs-person card bg-base-100 shadow-md border border-base-200 max-w-xs text-center",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.pricing-tables",
			comp: componentEntry("p_website.pricing-tables", map[string]any{
				"defaults": map[string]any{
					"tagName":   "div",
					"droppable": true,
					"attributes": map[string]any{
						"data-gjs-type": "p_website.pricing-tables",
						"class":         "gjs-pricing grid grid-cols-1 md:grid-cols-2 gap-6",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.section-header",
			comp: componentEntry("p_website.section-header", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type":     "p_website.section-header",
						"class":             "gjs-section-header section-header",
						"data-align":        "center",
						"data-header-style": "default",
					},
					"traits": []any{idTrait(), alignTrait(), headerStyleTrait()},
				},
				"init": sectionHeaderInit,
			}, nil),
		},
		{
			id: "p_website.slider",
			comp: componentEntry("p_website.slider", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.slider",
						"class":         "gjs-slider w-full",
					},
					"script": sliderScript,
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.tabs",
			comp: componentEntry("p_website.tabs", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.tabs",
						"class":         "gjs-tabs w-full",
					},
					"script": tabsScript,
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.plugin-catalog",
			comp: componentEntry("p_website.plugin-catalog", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.plugin-catalog",
						"class":         "gjs-plugin-catalog w-full",
					},
					"script": pluginCatalogScript,
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.testimonial",
			comp: componentEntry("p_website.testimonial", map[string]any{
				"defaults": map[string]any{
					"tagName": "blockquote",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.testimonial",
						"class":         "gjs-testimonial card bg-base-100 shadow-md border border-base-200 border-l-4 border-l-primary max-w-md",
					},
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.toggleable",
			comp: componentEntry("p_website.toggleable", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.toggleable",
						"class":         "gjs-toggleable w-full max-w-xl",
					},
					"script": toggleableScript,
					"traits": []any{idTrait()},
				},
			}, nil),
		},
		{
			id: "p_website.text",
			comp: Component{
				Extend:      "text",
				IsComponent: isComponentType("p_website.text"),
				Model: map[string]any{
					"defaults": map[string]any{
						"tagName":  "p",
						"editable": true,
						"attributes": map[string]any{
							"data-gjs-type": "p_website.text",
							"class":         "gjs-text text-base-content/80 leading-relaxed max-w-prose",
						},
						"traits": []any{idTrait()},
					},
				},
			},
		},
		{
			id: "p_website.bar-counter",
			comp: componentEntry("p_website.bar-counter", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.bar-counter",
						"class":         "gjs-bar-counter w-full max-w-md",
						"data-value":    "75",
						"data-duration": "1200",
						"data-suffix":   "%",
					},
					"traits": counterAttrsTraits(),
					"script": barCounterScript,
				},
			}, nil),
		},
		{
			id: "p_website.circle-counter",
			comp: componentEntry("p_website.circle-counter", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.circle-counter",
						"class":         "gjs-circle-counter relative w-32 text-center mx-auto",
						"data-value":    "80",
						"data-duration": "1200",
						"data-suffix":   "%",
					},
					"traits": counterAttrsTraits(),
					"script": circleCounterScript,
				},
			}, nil),
		},
		{
			id: "p_website.countdown-counter",
			comp: componentEntry("p_website.countdown-counter", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.countdown-counter",
						"class":         "gjs-countdown stats stats-vertical sm:stats-horizontal shadow bg-base-100 border border-base-200 rounded-box",
						"data-target":   "",
					},
					"traits": []any{
						map[string]any{"type": "text", "name": "data-target", "label": "Target (ISO date)"},
					},
					"script": countdownScript,
				},
			}, nil),
		},
		{
			id: "p_website.number-counter",
			comp: componentEntry("p_website.number-counter", map[string]any{
				"defaults": map[string]any{
					"tagName": "div",
					"attributes": map[string]any{
						"data-gjs-type": "p_website.number-counter",
						"class":         "gjs-number-counter stat bg-base-100 border border-base-200 rounded-box shadow place-items-center max-w-xs mx-auto p-6",
						"data-value":    "1000",
						"data-duration": "1500",
						"data-suffix":   "+",
					},
					"traits": counterAttrsTraits(),
					"script": numberCounterScript,
				},
			}, nil),
		},
	}
	for _, item := range components {
		RegisterComponent(app, item.id, item.comp)
	}

	RegisterTrait(app, "p_website.src-url", Trait{
		EventCapture: []string{"input", "change"},
		CreateInput:  srcURLCreateInput,
		OnEvent:      srcURLOnEvent,
		OnUpdate:     srcURLOnUpdate,
	})
	RegisterTrait(app, "p_website.nav-links", Trait{
		NoLabel:       true,
		TemplateInput: `<div data-input class="w-full"></div>`,
		EventCapture:  []string{"input", "change", "click"},
		CreateInput:   navLinksCreateInput,
		OnEvent:       navLinksOnEvent,
		OnUpdate:      navLinksOnUpdate,
	})

	defaultCSS, err := mustAssetString("grapesjs_theme.css")
	if err != nil {
		return err
	}
	tailwindCSS, err := mustAssetString("grapesjs_tailwind_theme.css")
	if err != nil {
		return err
	}
	daisyCSS, err := mustAssetString("grapesjs_daisyui_theme.css")
	if err != nil {
		return err
	}
	kdsCSS, err := mustAssetString("grapesjs_kds_theme.css")
	if err != nil {
		return err
	}
	kdsJS, err := mustAssetString("grapesjs_kds_theme.js")
	if err != nil {
		return err
	}

	themes := []struct {
		id    string
		theme Theme
	}{
		{
			id: "p_website.default",
			theme: Theme{
				Label:       "Default",
				CSS:         defaultCSS,
				Stylesheets: []string{defaultThemeFontsCSS},
			},
		},
		{
			id: "p_website.mvp",
			theme: Theme{
				Label:       "MVP.css",
				Stylesheets: []string{"https://andybrewer.github.io/mvp/mvp.css"},
			},
		},
		{
			id: "p_website.tacit",
			theme: Theme{
				Label:       "Tacit",
				Stylesheets: []string{"https://cdn.jsdelivr.net/gh/yegor256/tacit@gh-pages/tacit-css-1.9.7.min.css"},
			},
		},
		{
			id: "p_website.pico",
			theme: Theme{
				Label:       "Pico",
				Stylesheets: []string{"https://cdn.jsdelivr.net/npm/@picocss/pico@2/css/pico.min.css"},
			},
		},
		{
			id: "p_website.water",
			theme: Theme{
				Label:       "Water.css",
				Stylesheets: []string{"https://cdn.jsdelivr.net/npm/water.css@2/out/water.css"},
			},
		},
		{
			id: "p_website.marx",
			theme: Theme{
				Label:       "Marx",
				Stylesheets: []string{"https://cdn.jsdelivr.net/npm/marx-css@5/css/marx.min.css"},
			},
		},
		{
			id: "p_website.tailwind",
			theme: Theme{
				Label:   "Tailwind CSS",
				Scripts: []string{"https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4"},
				CSSType: "text/tailwindcss",
				CSS:     tailwindCSS,
				Stylesheets: []string{
					"https://api.fontshare.com/v2/css?f[]=satoshi@300,400,500,600,700&display=swap",
					"https://fonts.googleapis.com/css2?family=Roboto+Mono:wght@400;500;600;700&display=swap",
				},
			},
		},
		{
			id: "p_website.daisyui",
			theme: Theme{
				Label:       "DaisyUI",
				Scripts:     []string{"https://cdn.jsdelivr.net/npm/@tailwindcss/browser@4"},
				Stylesheets: []string{"https://cdn.jsdelivr.net/npm/daisyui@5"},
				CSS:         daisyCSS,
			},
		},
		{
			id: "p_website.kds",
			theme: Theme{
				Label:       "KDS Tagore",
				Stylesheets: []string{kdsThemeFontsCSS},
				CSS:         kdsCSS,
				JS:          kdsJS,
			},
		},
		{
			id:    "p_website.custom",
			theme: Theme{Label: "Custom"},
		},
	}
	for _, item := range themes {
		RegisterTheme(app, item.id, item.theme)
	}
	return nil
}
