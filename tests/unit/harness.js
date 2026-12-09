// Browser-shaped doubles for the two entry modules. The entry modules read the
// global document, window, fetch and FormData at import time, so each case
// installs fresh doubles and imports the module with a cache-busting query.

export class FakeFormData {
  constructor(form) {
    this.form = form;
  }

  get(name) {
    const values = (this.form && this.form.values) || {};
    return Object.prototype.hasOwnProperty.call(values, name) ? values[name] : null;
  }
}

export function makeRoot(id) {
  let banner = "";
  let content = "";
  const root = {
    id,
    dataset: {},
    get innerHTML() {
      return banner + content;
    },
    set innerHTML(value) {
      content = String(value);
      banner = "";
    },
    insertAdjacentHTML(position, html) {
      if (position === "afterbegin") {
        banner = String(html) + banner;
      } else {
        content = content + String(html);
      }
    },
    querySelector(selector) {
      if (selector !== "[data-failure]" || banner === "") return null;
      return {
        remove() {
          banner = "";
        },
      };
    },
  };
  return root;
}

export function makeDocument(root, fields = {}) {
  const listeners = { submit: [], click: [] };
  const doc = {
    getElementById(id) {
      return root && root.id === id ? root : null;
    },
    querySelector(selector) {
      return Object.prototype.hasOwnProperty.call(fields, selector) ? fields[selector] : null;
    },
    addEventListener(type, handler) {
      if (!listeners[type]) listeners[type] = [];
      listeners[type].push(handler);
    },
    dispatch(type, target) {
      const event = { target, preventDefault() {} };
      for (const handler of listeners[type] || []) handler(event);
    },
    listeners,
  };
  return doc;
}

export function makeTarget(map) {
  return {
    closest(selector) {
      return Object.prototype.hasOwnProperty.call(map, selector) ? map[selector] : null;
    },
  };
}

export function makeForm(dataset, values, selector) {
  const form = {
    dataset,
    values,
    closest(candidate) {
      return candidate === selector ? form : null;
    },
  };
  return form;
}

export function makeMatchMedia(matches) {
  const listeners = [];
  return {
    matches,
    addEventListener(type, handler) {
      if (type === "change") listeners.push(handler);
    },
    emit(next) {
      this.matches = next.matches;
      for (const handler of listeners) handler(next);
    },
  };
}

export function makeResponse(spec) {
  const status = spec.status === undefined ? 200 : spec.status;
  return {
    ok: spec.ok === undefined ? status >= 200 && status < 300 : spec.ok,
    status,
    async json() {
      if (spec.jsonError) throw new Error("response body is not JSON");
      return spec.body === undefined ? null : spec.body;
    },
  };
}

export function makeFetch(queue) {
  const calls = [];
  async function fetchImpl(url, options = {}) {
    calls.push({ url, options });
    if (queue.length === 0) throw new Error(`unexpected fetch ${url}`);
    const next = queue.shift();
    const spec = typeof next === "function" ? next(url, options) : next;
    if (spec instanceof Error) throw spec;
    if (spec && Object.prototype.hasOwnProperty.call(spec, "throw")) throw spec.throw;
    return makeResponse(spec || {});
  }
  fetchImpl.calls = calls;
  fetchImpl.queue = queue;
  return fetchImpl;
}

export function installGlobals({ document: doc, fetch: fetchImpl, matchMedia }) {
  globalThis.document = doc;
  globalThis.window = {
    matchMedia: typeof matchMedia === "function" ? matchMedia : undefined,
  };
  globalThis.fetch = fetchImpl;
  globalThis.FormData = FakeFormData;
}

export function flush() {
  return new Promise((resolve) => setImmediate(resolve));
}

export function jsonOf(call) {
  return JSON.parse(call.options.body);
}
