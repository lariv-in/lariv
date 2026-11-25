// Language factories keyed by the `language` attribute of <lariv-input-code-textarea>.
// A factory returns CodeMirror extensions for one editor instance.
const factories = new Map();

// Names become part of a URL (see lariv-code-language-<name>.js), so keep them to a safe slug.
const namePattern = /^[a-z][a-z0-9-]*$/;

export function isValidCodeLanguageName(name) {
  return namePattern.test(name);
}

export function registerCodeLanguage(name, factory) {
  if (!isValidCodeLanguageName(name)) {
    throw new Error(`code language name "${name}" must match ${namePattern}`);
  }
  if (typeof factory !== "function") {
    throw new TypeError(`code language "${name}" needs a factory function`);
  }
  if (factories.has(name)) {
    throw new Error(`code language "${name}" is already registered`);
  }
  factories.set(name, factory);
}

export function findCodeLanguage(name) {
  return factories.get(name) ?? null;
}
