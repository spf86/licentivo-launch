// Licentivo-aligned color mode manager: supports 'light', 'dark', 'gray-blue',
// and 'system' (via prefers-color-scheme), independent of merchant brand accent
// themes stored on html[data-theme].
const STORAGE_KEY = "launch_color_mode";
const LEGACY_LICENTIVO_KEY = "licentivo_theme_v2";
const CYCLE = ["light", "dark", "gray-blue"];
const VALID_PREFERENCES = new Set(["system", ...CYCLE]);

const ICONS = {
  light: '<svg class="theme-control-icon" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="4"></circle><path d="M12 2v2.2M12 19.8V22M4.93 4.93l1.56 1.56M17.51 17.51l1.56 1.56M2 12h2.2M19.8 12H22M4.93 19.07l1.56-1.56M17.51 6.49l1.56-1.56"></path></svg>',
  dark: '<svg class="theme-control-icon" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"></path></svg>',
  "gray-blue": '<svg class="theme-control-icon" viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="3.5" width="17" height="17" rx="4"></rect><path d="M12 3.5v17M3.5 12h17"></path><path d="M12 3.5h4.5a4 4 0 0 1 4 4V12H12V3.5z" fill="currentColor" stroke="none" opacity=".42"></path></svg>',
};

const MODE_LABELS = {
  light: ["theme.light", "浅色模式", "Light mode"],
  dark: ["theme.dark", "暗夜模式", "Dark mode"],
  "gray-blue": ["theme.gray_blue", "灰蓝模式", "Gray-blue mode"],
};

function systemMode() {
  try {
    return globalThis.matchMedia?.("(prefers-color-scheme: dark)").matches ? "dark" : "light";
  } catch {
    return "light";
  }
}

export function getColorPreference() {
  try {
    const saved = localStorage.getItem(STORAGE_KEY) || localStorage.getItem(LEGACY_LICENTIVO_KEY) || "";
    if (VALID_PREFERENCES.has(saved)) return saved;
  } catch {}
  return "system";
}

export function resolveColorMode(preference = getColorPreference()) {
  if (CYCLE.includes(preference)) return preference;
  return systemMode();
}

export function getColorMode() {
  return globalThis.document?.documentElement?.dataset?.colorMode || resolveColorMode();
}

export function applyColorMode(preference = getColorPreference(), notify = true) {
  const pref = VALID_PREFERENCES.has(preference) ? preference : "system";
  const mode = resolveColorMode(pref);
  if (typeof document !== "undefined" && document.documentElement) {
    document.documentElement.dataset.colorMode = mode;
    document.documentElement.dataset.colorPreference = pref;
  }
  if (notify && typeof window !== "undefined" && typeof CustomEvent === "function") {
    window.dispatchEvent(new CustomEvent("launch:colorschemechange", {detail: {mode, preference: pref}}));
  }
  return mode;
}

export function setColorPreference(preference) {
  const next = VALID_PREFERENCES.has(preference) ? preference : "system";
  try {
    localStorage.setItem(STORAGE_KEY, next);
  } catch {}
  return applyColorMode(next, true);
}

export function cycleColorMode() {
  const current = getColorMode();
  const next = CYCLE[(CYCLE.indexOf(current) + 1) % CYCLE.length];
  return setColorPreference(next);
}

function escapeAttr(value) {
  return String(value ?? "").replace(/[&<>"']/g, c => ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"}[c]));
}

function resolveModeLabel(entry, translate) {
  const [key, zhFallback, enFallback] = entry;
  const translated = translate(key, zhFallback);
  if (translated && translated !== zhFallback) return translated;
  const lang = String(globalThis.document?.documentElement?.lang || "zh-CN").toLowerCase();
  return lang.startsWith("zh") ? zhFallback : enFallback;
}

function modeMetadata(mode, translate = (_k, fb) => fb) {
  const current = CYCLE.includes(mode) ? mode : "light";
  const next = CYCLE[(CYCLE.indexOf(current) + 1) % CYCLE.length];
  const curLabel = resolveModeLabel(MODE_LABELS[current], translate);
  const nextLabel = resolveModeLabel(MODE_LABELS[next], translate);
  return {
    current,
    next,
    pressed: current !== "light",
    icon: ICONS[current],
    ariaLabel: nextLabel,
    title: `${curLabel} → ${nextLabel}`,
  };
}

export function themeControlHTML(translate = (_k, fb) => fb) {
  const meta = modeMetadata(getColorMode(), translate);
  return `<button type="button" class="theme-control" data-action="cycle-color-mode" data-theme-control="true" data-color-mode="${meta.current}" aria-pressed="${meta.pressed}" aria-label="${escapeAttr(meta.ariaLabel)}" title="${escapeAttr(meta.title)}">${meta.icon}</button>`;
}

export function syncThemeControls(root = document, translate = (_k, fb) => fb) {
  if (!root?.querySelectorAll) return;
  const meta = modeMetadata(getColorMode(), translate);
  for (const button of root.querySelectorAll("[data-theme-control]")) {
    button.dataset.colorMode = meta.current;
    button.setAttribute("aria-pressed", String(meta.pressed));
    button.setAttribute("aria-label", meta.ariaLabel);
    button.setAttribute("title", meta.title);
    button.innerHTML = meta.icon;
  }
  const pref = getColorPreference();
  for (const select of root.querySelectorAll("[data-color-preference]")) {
    if (select.value !== pref) select.value = pref;
  }
}

export function initColorMode() {
  if (typeof document === "undefined") return "light";
  const mode = applyColorMode(getColorPreference(), false);
  try {
    const media = window.matchMedia?.("(prefers-color-scheme: dark)");
    media?.addEventListener?.("change", () => {
      if (getColorPreference() === "system") applyColorMode("system", true);
    });
    window.addEventListener?.("storage", event => {
      if (event.key === STORAGE_KEY || event.key === LEGACY_LICENTIVO_KEY) {
        applyColorMode(getColorPreference(), true);
      }
    });
  } catch {}
  return mode;
}

if (typeof document !== "undefined") {
  initColorMode();
}
