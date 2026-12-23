import assert from "node:assert/strict";
import test from "node:test";
import {
  getColorPreference,
  resolveColorMode,
  getColorMode,
  applyColorMode,
  setColorPreference,
  cycleColorMode,
  themeControlHTML,
} from "../internal/httpapi/web/theme.js";
import {prepareInterfaceLocale, interfaceText} from "../internal/httpapi/web/interface-locale.js";
import fs from "node:fs/promises";

test("theme manager cycles light -> dark -> gray-blue -> light and supports system and Licentivo storage fallback", () => {
  const store = new Map();
  let prefersDark = false;
  const originalStorage = globalThis.localStorage;
  const originalDocument = globalThis.document;
  const originalMatchMedia = globalThis.matchMedia;
  try {
    globalThis.localStorage = {
      getItem: key => (store.has(key) ? store.get(key) : null),
      setItem: (key, value) => store.set(key, String(value)),
      removeItem: key => store.delete(key),
    };
    globalThis.document = {documentElement: {dataset: {}}};
    globalThis.matchMedia = () => ({matches: prefersDark, addEventListener() {}});

    assert.equal(getColorPreference(), "system");
    assert.equal(resolveColorMode(), "light");
    prefersDark = true;
    assert.equal(resolveColorMode(), "dark");

    store.set("licentivo_theme_v2", "gray-blue");
    assert.equal(getColorPreference(), "gray-blue");
    assert.equal(applyColorMode(), "gray-blue");
    assert.equal(globalThis.document.documentElement.dataset.colorMode, "gray-blue");

    assert.equal(setColorPreference("light"), "light");
    assert.equal(getColorMode(), "light");
    assert.match(themeControlHTML(), /aria-pressed="false"/);

    assert.equal(cycleColorMode(), "dark");
    assert.equal(globalThis.document.documentElement.dataset.colorMode, "dark");
    assert.match(themeControlHTML(), /aria-pressed="true"/);

    assert.equal(cycleColorMode(), "gray-blue");
    assert.equal(globalThis.document.documentElement.dataset.colorMode, "gray-blue");

    assert.equal(cycleColorMode(), "light");
    assert.equal(globalThis.document.documentElement.dataset.colorMode, "light");
  } finally {
    globalThis.localStorage = originalStorage;
    globalThis.document = originalDocument;
    globalThis.matchMedia = originalMatchMedia;
  }
});

test("ko and ru fall back to English interface catalog only when server site.ui string is absent", async () => {
  const directory = new URL("../internal/httpapi/web/interface-locales/", import.meta.url);
  const originalFetch = globalThis.fetch;
  try {
    globalThis.fetch = async url => {
      const filename = String(url).split("/").at(-1);
      return {ok: true, json: async () => JSON.parse(await fs.readFile(new URL(filename, directory), "utf8"))};
    };
    await prepareInterfaceLocale("ko");
    await prepareInterfaceLocale("ru");
    assert.equal(interfaceText("查看授权交付", "ko", "라이선스 전달 보기"), "라이선스 전달 보기");
    assert.notEqual(interfaceText("查看授权交付", "ko"), "查看授权交付");
    assert.notEqual(interfaceText("查看授权交付", "ru"), "查看授权交付");
  } finally {
    globalThis.fetch = originalFetch;
  }
});
