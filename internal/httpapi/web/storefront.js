import {policyNotice} from "./policy-content.js";
import {operationID} from "./operation-id.js";
import {paymentNames} from "./workspace.js";

const FIRST_PARTY_SCREENSHOT = /^\/api\/v1\/product-document-images\/[A-Za-z0-9-]{1,64}$/;

export const esc = value =>
  String(value ?? "").replace(/[&<>"']/g, ch => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    '"': "&quot;",
    "'": "&#39;",
  }[ch]));

export const downloadPlatforms = [
  {key: "windows", label: "Windows", accept: ".exe,.msi,.msix,.zip", formats: "EXE、MSI、MSIX 或 ZIP"},
  {key: "macos", label: "macOS", accept: ".dmg,.pkg,.zip", formats: "DMG、PKG 或 ZIP"},
  {key: "ios", label: "iOS", accept: ".ipa", formats: "IPA"},
  {key: "android", label: "Android", accept: ".apk,.aab,.xapk", formats: "APK、AAB 或 XAPK"},
];

export function sanitizeScreenshotURL(url) {
  const trimmed = String(url || "").trim();
  return FIRST_PARTY_SCREENSHOT.test(trimmed) ? trimmed : "";
}

export function validProductScreenshots(product) {
  const raw = product?.content?.screenshots;
  if (!Array.isArray(raw)) return [];
  const out = [];
  const seen = new Set();
  for (const item of raw) {
    const url = sanitizeScreenshotURL(item?.url);
    if (!url || seen.has(url)) continue;
    seen.add(url);
    out.push({url, alt: Array.from(String(item?.alt || "").trim()).slice(0, 160).join("")});
    if (out.length >= 6) break;
  }
  return out;
}

export function formatBytes(value) {
  const bytes = Number(value) || 0;
  if (bytes <= 0) return "";
  const units = ["B", "KB", "MB", "GB"];
  const index = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / 1024 ** index).toFixed(index ? 1 : 0)} ${units[index]}`;
}

export function formatUploadProgress(label, loaded, total) {
  const safeLoaded = Math.max(0, Number(loaded) || 0);
  const safeTotal = Math.max(0, Number(total) || 0);
  const percent = safeTotal > 0 ? Math.min(100, Math.round((safeLoaded * 100) / safeTotal)) : 0;
  const sizeText = safeTotal > 0
    ? `${formatBytes(safeLoaded) || "0 B"} / ${formatBytes(safeTotal)}`
    : formatBytes(safeLoaded);
  return {
    percent,
    label: String(label || "").trim(),
    detail: [sizeText, safeTotal > 0 ? `${percent}%` : ""].filter(Boolean).join(" · "),
  };
}

export function planPurchaseOptions(plan) {
  if (plan?.purchase_type === "perpetual") return [];
  if (plan?.purchase_options?.length) return plan.purchase_options;
  return [1, 3, 6, 12].map(periods => ({
    periods,
    amount_minor: (Number(plan?.amount_minor) || 0) * periods,
    enabled: true,
  }));
}

export function enabledPurchaseOptions(plan) {
  return planPurchaseOptions(plan).filter(option => option.enabled);
}

function saleTermPlan(plan) {
  return plan && plan.purchase_type !== "perpetual" && !plan.preview_only && plan.allow_purchase !== false;
}

export function optionSavingsPercent(plan, periods) {
  const count = Number(periods) || 0;
  if (count <= 1 || !saleTermPlan(plan)) return 0;
  const options = enabledPurchaseOptions(plan);
  const monthly = options.find(item => Number(item.periods) === 1);
  const target = options.find(item => Number(item.periods) === count);
  if (!monthly || !target || monthly.amount_minor <= 0 || target.amount_minor <= 0) return 0;
  const baseline = BigInt(Math.trunc(monthly.amount_minor)) * BigInt(count);
  const actual = BigInt(Math.trunc(target.amount_minor));
  if (actual >= baseline) return 0;
  const saved = Number(((baseline - actual) * 100n) / baseline);
  return saved >= 1 && saved <= 95 ? saved : 0;
}

export function availableBillingPeriods(plans = []) {
  const set = new Set();
  for (const plan of plans) {
    if (!saleTermPlan(plan)) continue;
    for (const option of enabledPurchaseOptions(plan)) {
      if (Number(option.periods) > 0) set.add(Number(option.periods));
    }
  }
  const sorted = [...set].sort((a, b) => a - b);
  return sorted.length >= 2 ? sorted : [];
}

export function maxPeriodSavings(plans = [], periods) {
  let best = 0;
  for (const plan of plans) {
    const pct = optionSavingsPercent(plan, periods);
    if (pct > best) best = pct;
  }
  return best;
}

export function resolvePlanOffer(plan, preferredPeriods = 0) {
  if (plan?.purchase_type === "perpetual") {
    return {isPerpetual: true, periods: 1, amountMinor: plan.amount_minor, savingsPercent: 0};
  }
  const options = enabledPurchaseOptions(plan);
  if (!options.length) {
    return {isPerpetual: false, periods: 0, amountMinor: 0, savingsPercent: 0};
  }
  const requested = Number(preferredPeriods) || 0;
  // When a plan does not offer the selected term, show its closest term
  // (the shorter one on a tie) instead of silently jumping to the first.
  const chosen = options.find(item => Number(item.periods) === requested)
    || (requested > 0
      ? [...options].sort((a, b) => Math.abs(a.periods - requested) - Math.abs(b.periods - requested) || a.periods - b.periods)[0]
      : options[0]);
  return {
    isPerpetual: false,
    periods: Number(chosen.periods),
    amountMinor: chosen.amount_minor,
    savingsPercent: optionSavingsPercent(plan, chosen.periods),
  };
}

// English needs a singular unit for one device; other catalogs already use
// count-neutral wording (e.g. 台设备, 台, 席位).
export function devicePhrase(plan, t, locale = "") {
  const count = Number(plan?.snapshot?.max_devices) || 1;
  const floating = plan?.snapshot?.license_model === "floating";
  if (count === 1 && /^en\b/i.test(String(locale))) return floating ? "1 concurrent seat" : "1 device";
  return `${count} ${floating ? t("common.seat", "个同时使用席位") : t("common.device", "台设备")}`;
}

export function publicPlanBenefits(plan, t, locale = "") {
  if (plan.highlights?.length) return plan.highlights;
  if (plan.snapshot?.license_model === "external") {
    return [t("plans.external_licensing", "使用商家自有授权系统；购买后在客户中心查看交付")];
  }
  const benefits = [devicePhrase(plan, t, locale)];
  if (plan.snapshot?.offline_mode === "limited") benefits.push(t("plans.offline_limited", "支持有限离线使用"));
  if (plan.snapshot?.offline_mode === "permanent") benefits.push(t("plans.offline_permanent", "支持长期离线使用"));
  if (plan.snapshot?.self_release_limit) {
    benefits.push(`${t("plans.self_release", "可自助解绑设备")} ${plan.snapshot.self_release_limit} ${t("common.times", "次")}`);
  }
  if (plan.snapshot?.features?.length) benefits.push(...plan.snapshot.features);
  return benefits;
}

export function renderProductShowcase(product, selectedIndex = 0) {
  const screenshots = validProductScreenshots(product);
  if (!screenshots.length) return "";
  const activeIndex = Math.max(0, Math.min(screenshots.length - 1, Number(selectedIndex) || 0));
  const active = screenshots[activeIndex];
  const caption = active.alt || product.name || "";
  const thumbs = screenshots.length > 1
    ? `<div class="showcase-thumbs" role="tablist" aria-label="${esc(product.name)}">
        ${screenshots.map((shot, idx) => `
          <button type="button" class="showcase-thumb ${idx === activeIndex ? "active" : ""}"
            role="tab" aria-selected="${idx === activeIndex}"
            data-action="select-screenshot" data-index="${idx}"
            aria-label="${esc(shot.alt || `${product.name} ${idx + 1}`)}">
            <img src="${esc(shot.url)}" alt="" loading="lazy">
          </button>`).join("")}
      </div>`
    : "";
  return `
    <aside class="product-showcase" data-product-showcase>
      <div class="showcase-chrome" aria-hidden="true">
        <span class="showcase-dots"><i></i><i></i><i></i></span>
        <span class="showcase-caption" data-showcase-caption>${esc(caption)}</span>
      </div>
      <figure class="hero-screenshot-stage">
        <img data-showcase-stage-img src="${esc(active.url)}" alt="${esc(caption)}" loading="eager">
      </figure>
      ${thumbs}
    </aside>`;
}

export function renderProductCards(products, helpers) {
  const {t, productVersionSummary, productDocsStart, hasProductDownloads} = helpers;
  return `
    <div class="grid">
      ${products.map(product => {
        const docsStart = productDocsStart(product);
        const shots = validProductScreenshots(product);
        const cover = shots[0]
          ? `<a class="product-card-cover" href="#/product/${encodeURIComponent(product.slug)}" tabindex="-1" aria-hidden="true">
               <img src="${esc(shots[0].url)}" alt="" loading="lazy">
             </a>`
          : "";
        return `
          <article class="card product-card">
            ${cover}
            <div class="product-card-body">
              <p class="eyebrow">${esc(productVersionSummary(product) || t("home.product_fallback", "产品"))}</p>
              <h2><a class="card-title-link" href="#/product/${encodeURIComponent(product.slug)}">${esc(product.name)}</a></h2>
              <p>${esc(product.content?.summary || t("home.card_fallback", "查看产品功能、套餐与下载信息。"))}</p>
            </div>
            <p class="product-card-scope">${esc(t("home.product_scope", "独立产品 · 专属套餐、下载与授权"))}</p>
            <div class="actions">
              <a class="button" href="#/product/${encodeURIComponent(product.slug)}">${esc(t("common.view_product", "查看产品"))}</a>
              ${docsStart ? `<a class="button secondary" href="#/docs/${encodeURIComponent(product.slug)}/${encodeURIComponent(docsStart)}">${esc(t("nav.docs", "产品文档"))}</a>` : ""}
              ${hasProductDownloads(product) ? `<a class="button secondary" href="#/download/${encodeURIComponent(product.slug)}">${esc(t("common.download", "下载"))}</a>` : ""}
            </div>
          </article>`;
      }).join("")}
    </div>`;
}

export function renderProductDirectory(site, helpers) {
  const {t, empty} = helpers;
  const {brand, products} = site;
  if (!products.length) {
    return empty(t("home.preparing", "产品正在准备"), t("home.preparing_body", "站长发布产品后会显示在这里。"));
  }
  const pending = !site.translation_ready
    ? `<div class="notice warning">${esc(site.interface_language_only ? t("translation.original", "商家内容暂时显示原文。") : t("translation.preparing", "所选语言的内容正在生成，当前显示原文。"))}</div>`
    : "";
  return `
    ${pending}
    <section class="catalog-hero">
      <div>
        <p class="eyebrow">${esc(brand.tagline || t("section.products", "产品"))}</p>
        <h1>${esc(t("home.choose_product", "选择软件产品"))}</h1>
        <p>${esc(t("home.choose_product_body", "每个产品都有独立的介绍、安装包和销售套餐。进入产品后再选择对应套餐。"))}</p>
      </div>
      <span class="pill">${products.length} ${esc(t("home.product_count", "个产品"))}</span>
    </section>
    <section class="section product-directory" aria-labelledby="product-directory-title">
      <div class="section-head">
        <div>
          <p class="eyebrow">${esc(t("section.products", "产品"))}</p>
          <h2 id="product-directory-title">${esc(t("home.all_products", "全部产品"))}</h2>
        </div>
      </div>
      ${renderProductCards(products, helpers)}
    </section>`;
}

export function renderProductLanding(site, uiState = {}, helpers) {
  const {
    t, empty, prose, money, moneyMinor, term, periodLabel,
    productVersionSummary, productDocsStart, hasProductDownloads,
  } = helpers;
  const {brand, product, plans, environment} = site;
  const content = product?.content || {};
  if (!product) {
    return empty(t("home.preparing", "产品正在准备"), t("home.preparing_body", "站长发布产品后会显示在这里。"));
  }
  const pending = !site.translation_ready
    ? `<div class="notice warning">${esc(site.interface_language_only ? t("translation.original", "商家内容暂时显示原文。") : t("translation.preparing", "所选语言的内容正在生成，当前显示原文。"))}</div>`
    : "";
  const sandboxNotice = environment === "sandbox"
    ? `<div class="notice warning">${esc(t("home.test_notice", "测试环境：支付使用沙箱，不会产生真实扣款。"))}</div>`
    : "";
  const downloadVersion = productVersionSummary(product);
  const showcase = renderProductShowcase(product, uiState.screenshotIndex || 0);
  const periods = availableBillingPeriods(plans);
  // The server renders each plan's first enabled option. Select a shared
  // default only when all purchasable term plans start on the same period.
  const termPlans = plans.filter(saleTermPlan);
  const defaults = new Set(termPlans.map(plan => resolvePlanOffer(plan).periods));
  const activePeriods = periods.includes(Number(uiState.selectedPeriods))
    ? Number(uiState.selectedPeriods)
    : (defaults.size === 1 ? [...defaults][0] : 0);

  const periodSwitcher = periods.length
    ? `<div class="segmented billing-switcher" role="group" aria-label="${esc(t("checkout.choose_period", "选择购买期限"))}">
        ${periods.map(count => {
          const savePct = maxPeriodSavings(termPlans, count);
          // A shared discount must apply to every card selling this period.
          const shared = termPlans.every(plan => !enabledPurchaseOptions(plan).some(opt => Number(opt.periods) === count)
            || optionSavingsPercent(plan, count) === savePct);
          const saveBadge = savePct > 0 && shared
            ? `<span class="billing-save-chip">${esc(t("plans.save_percent", "省 {percent}%").replace("{percent}", String(savePct)))}</span>`
            : "";
          return `<button type="button" class="${count === activePeriods ? "selected" : ""}"
            aria-pressed="${count === activePeriods}"
            data-action="select-billing-period" data-periods="${count}">
            <span>${esc(periodLabel(count))}</span>${saveBadge}
          </button>`;
        }).join("")}
      </div>`
    : `<p class="hint">${esc(t("plans.no_auto", "固定期限购买不会自动扣款"))}</p>`;

  const planCards = plans.map((plan, index) => {
    const offer = resolvePlanOffer(plan, activePeriods);
    const unavailable = !plan.preview_only && (plan.allow_purchase === false || !offer.periods);
    const priceText = offer.isPerpetual
      ? money(plan)
      : (offer.periods ? moneyMinor(plan.currency, offer.amountMinor) : t("common.price_pending", "价格待确认"));
    const termText = offer.isPerpetual
      ? term(plan)
      : (offer.periods ? periodLabel(offer.periods) : "");
    const savingsTag = offer.savingsPercent > 0
      ? `<span class="pill plan-savings-pill">${esc(t("plans.save_percent", "省 {percent}%").replace("{percent}", String(offer.savingsPercent)))}</span>`
      : "";
    const terms = enabledPurchaseOptions(plan).map(opt => Number(opt.periods));
    const optionSummary = offer.isPerpetual ? term(plan) : terms.map(count => periodLabel(count)).join(" / ");
    // A missing intermediate term can also fall back to a shorter offer.
    const exceedsLimit = saleTermPlan(plan) && terms.length > 0 && activePeriods > Math.max(...terms);
    const limitID = `plan-term-limit-${index}`;
    return `
      <article class="card public-plan-card ${plan.featured ? "featured" : ""}">
        <div class="plan-card-head">
          <div>
            <p class="eyebrow">${esc(product.name)}</p>
            <h3>${esc(plan.name)}</h3>
          </div>
          ${plan.featured ? `<span class="pill plan-featured-badge">${esc(t("plans.recommended", "推荐套餐"))}</span>` : ""}
        </div>
        <div class="plan-price-block">
          <p class="price">
            <span class="price-amount">${esc(priceText)}</span>
            ${termText ? `<small class="price-term">/ ${esc(termText)}</small>` : ""}
          </p>
          ${savingsTag}
        </div>
        ${exceedsLimit ? `<p class="plan-term-limit" id="${limitID}">${esc(t("plans.max_term", "最长可购 {term}").replace("{term}", termText))}</p>` : ""}
        <p class="plan-summary">${esc(plan.summary || t("plans.summary_fallback", "购买后立即获得对应期限的软件使用权。"))}</p>
        <ul class="plan-features">${publicPlanBenefits(plan, t, helpers.locale).map(item => `<li>${esc(item)}</li>`).join("")}</ul>
        <p class="hint plan-card-meta">${esc(optionSummary)}</p>
        <button class="${plan.preview_only ? "secondary" : ""} plan-cta"
          data-action="${plan.preview_only ? "purchase-unavailable" : "begin-checkout"}"
          data-product="${esc(product.slug)}"
          data-version="${esc(plan.version_id)}"
          data-periods="${offer.periods}"${exceedsLimit ? ` aria-describedby="${limitID}"` : ""}${unavailable ? " disabled" : ""}>
          ${esc(plan.preview_only ? t("plans.preview", "测试预览套餐") : unavailable ? t("checkout.unavailable", "该套餐暂未开放购买") : t("plans.choose", "选择套餐"))}
        </button>
      </article>`;
  }).join("");

  return `
    ${pending}
    ${sandboxNotice}
    <nav class="product-breadcrumb" aria-label="${esc(t("product.position", "当前位置"))}">
      <a href="#/home">${esc(t("home.all_products", "全部产品"))}</a>
      <span aria-hidden="true">/</span>
      <strong>${esc(product.name)}</strong>
    </nav>
    <section class="hero ${showcase ? "has-showcase" : ""}">
      <div class="hero-copy">
        <p class="eyebrow">${esc(brand.tagline || t("home.software_start", "软件，从这里开始"))}</p>
        <h1>${esc(product.name)}</h1>
        <p>${esc(content.summary || brand.description || t("home.summary_fallback", "产品正在准备中，欢迎稍后访问。"))}</p>
        <div class="actions">
          ${hasProductDownloads(product) ? `<a class="button" href="#/download/${encodeURIComponent(product.slug)}">${esc(t("common.download", "下载"))}${downloadVersion && downloadVersion !== "—" ? " · " + esc(downloadVersion) : ""}</a>` : ""}
          ${productDocsStart(product) ? `<a class="button secondary" href="#/docs/${encodeURIComponent(product.slug)}/${encodeURIComponent(productDocsStart(product))}">${esc(t("nav.docs", "产品文档"))}</a>` : ""}
          <a class="button secondary" href="#/account">${esc(t("common.account_center", "进入账号中心"))}</a>
        </div>
      </div>
      ${showcase}
    </section>
    ${content.features?.length ? `
      <section class="section grid feature-grid">
        ${content.features.map((feature, index) => `
          <article class="card feature">
            <span class="feature-index">${String(index + 1).padStart(2, "0")}</span>
            <h3>${esc(feature)}</h3>
          </article>`).join("")}
      </section>` : ""}
    ${content.description || content.requirements ? `
      <section class="card section product-about-card">
        <h2>${esc(t("product.about", "关于产品"))}</h2>
        ${content.description ? `<p class="product-description">${prose(content.description)}</p>` : ""}
        ${content.requirements ? `<div class="hint product-requirements-note"><strong>${esc(t("product.requirements", "系统要求"))}</strong><p>${prose(content.requirements)}</p></div>` : ""}
      </section>` : ""}
    <section class="section product-plans">
      <div class="section-head plans-section-head">
        <div>
          <p class="eyebrow">${esc(product.name)} · ${esc(t("section.plans", "套餐"))}</p>
          <h2>${esc(t("plans.for_product", "选择 {product} 套餐")).replace("{product}", esc(product.name))}</h2>
          <p class="hint">${esc(t("plans.product_scope", "以下套餐只适用于当前产品。"))}${periods.length ? " " + esc(t("plans.no_auto", "固定期限购买不会自动扣款")) : ""}</p>
        </div>
        ${periodSwitcher}
      </div>
      ${plans.length
        ? `<div class="grid plans-grid">${planCards}</div>`
        : empty(t("plans.soon", "套餐即将开放"), t("plans.soon_body", "商家正在准备销售套餐，可先创建账号。"))}
    </section>`;
}

export function renderCheckoutAccount({site, user, authMode = "register", pendingVerifyEmail = "", authEmail = pendingVerifyEmail}, t) {
  const mode = authMode === "login" ? "login" : "register";
  const accountBlock = user
    ? `<div class="checkout-account-pill">
        <span class="eyebrow">${esc(t("section.account", "账号"))}</span>
        <strong>${esc(user.email)}</strong>
      </div>`
    : `<section class="checkout-auth-box" aria-label="${esc(t("section.account", "账号"))}">
        <div class="checkout-auth-head">
          <strong>${esc(t("section.account", "账号"))}</strong>
          <div class="segmented checkout-auth-tabs" role="tablist">
            <button type="button" role="tab" class="${mode === "register" ? "selected" : ""}" aria-selected="${mode === "register"}" data-action="checkout-auth-mode" data-mode="register">${esc(t("checkout.new_customer", "新客户创建账号"))}</button>
            <button type="button" role="tab" class="${mode === "login" ? "selected" : ""}" aria-selected="${mode === "login"}" data-action="checkout-auth-mode" data-mode="login">${esc(t("checkout.existing_customer", "已有账号登录"))}</button>
          </div>
        </div>
        <input type="hidden" name="checkout_auth_mode" value="${mode}">
        ${pendingVerifyEmail ? `<div class="notice warning">${esc(t("toast.registration_sent", "如信息有效，验证邮件会发送至该地址"))}: <strong>${esc(pendingVerifyEmail)}</strong>. ${esc(t("checkout.verify_body", "验证邮箱后即可购买产品。"))}</div>` : ""}
        <div class="form-row">
          <label>${esc(t("auth.email", "邮箱"))}
            <input name="auth_email" type="email" value="${esc(authEmail)}" required maxlength="254" autocomplete="username" placeholder="you@example.com">
          </label>
          <label>${esc(t("auth.password", "密码"))}
            <input name="auth_password" type="password" required ${mode === "register" ? 'minlength="12" autocomplete="new-password"' : 'autocomplete="current-password"'} maxlength="128">
          </label>
        </div>
        <p class="field-help">${esc(mode === "register"
          ? (site.email_verification_required
              ? t("auth.register_body", "使用邮箱注册，购买前需要完成邮箱验证")
              : t("auth.password_help", "密码至少 12 个字符。"))
          : t("auth.login_body", "登录商家的账号，查看产品与权益"))}</p>
      </section>`;

  const submitLabel = user
    ? t("checkout.pay", "前往支付")
    : (mode === "login"
        ? t("checkout.login_and_pay", "登录并前往支付")
        : (site.email_verification_required
            ? t("auth.create", "创建账号")
            : t("checkout.create_and_pay", "创建账号并前往支付")));
  return {accountBlock, submitLabel};
}

export function renderCheckoutPage(context, helpers) {
  const {t, empty, money, moneyMinor, periodLabel} = helpers;
  const {site, user, versionID, preferredPeriods = 0} = context;
  const product = site?.product;
  const plan = (site?.plans || []).find(item => item.version_id === versionID);
  if (!product || !plan || plan.preview_only || plan.allow_purchase === false) {
    return empty(t("checkout.unavailable", "该套餐暂未开放购买"), t("checkout.unavailable_body", "请返回产品页查看当前可用套餐。"));
  }
  if (user && !user.verified && site.email_verification_required) {
    return empty(t("checkout.verify", "先验证邮箱"), t("checkout.verify_body", "验证邮箱后即可购买产品。"))
      + `<div class="actions"><a class="button" href="#/account">${esc(t("common.account_center", "进入账号中心"))}</a></div>`;
  }
  const options = enabledPurchaseOptions(plan);
  const offer = resolvePlanOffer(plan, preferredPeriods);
  // An explicit checkout term must still be on sale. Only older links omit it.
  if (!offer.periods || (preferredPeriods !== 0 && String(preferredPeriods) !== String(offer.periods))) {
    return empty(t("checkout.unavailable", "该套餐暂未开放购买"), t("checkout.unavailable_body", "请返回产品页查看当前可用套餐。"))
      + `<div class="actions"><a class="button" href="#/product/${encodeURIComponent(product.slug)}">${esc(t("common.back_product", "返回产品介绍"))}</a></div>`;
  }
  const key = operationID();
  const displayPrice = offer.isPerpetual ? money(plan) : moneyMinor(plan.currency, offer.amountMinor);
  const displayTerm = offer.isPerpetual ? t("common.permanent", "永久使用") : periodLabel(offer.periods);

  const periodPicker = offer.isPerpetual
    ? `<input type="hidden" name="purchase_periods" value="1">`
    : `<fieldset class="checkout-periods">
        <legend>${esc(t("checkout.choose_period", "选择购买期限"))}</legend>
        <div class="checkout-period-grid">
          ${options.map(option => {
            const pct = optionSavingsPercent(plan, option.periods);
            const checked = Number(option.periods) === offer.periods;
            return `
              <label class="checkout-period-option">
                <input type="radio" name="purchase_periods" value="${option.periods}" data-amount="${option.amount_minor}" ${checked ? "checked" : ""}>
                <span>
                  <span class="period-option-title">
                    <strong>${esc(periodLabel(option.periods))}</strong>
                    ${pct > 0 ? `<em class="period-save-tag">${esc(t("plans.save_percent", "省 {percent}%").replace("{percent}", String(pct)))}</em>` : ""}
                  </span>
                  <small class="period-option-price">${esc(moneyMinor(plan.currency, option.amount_minor))}</small>
                </span>
              </label>`;
          }).join("")}
        </div>
      </fieldset>`;

  const {accountBlock, submitLabel} = renderCheckoutAccount(context, t);
  const providers = site.payment_providers || [];
  // Without merchant highlights the benefit list already states the licensed
  // device count; with highlights, restate the authoritative licensed value.
  const deviceLine = plan.snapshot?.license_model === "external" || !plan.highlights?.length
    ? ""
    : `<p class="checkout-device-fact">${esc(devicePhrase(plan, t, helpers.locale))}</p>`;

  return `
    <section class="checkout-shell">
      <aside class="card checkout-summary-card">
        <p class="eyebrow">${esc(product.name)} · ${esc(t("section.checkout", "结账"))}</p>
        <h1>${esc(plan.name)}</h1>
        <div class="checkout-hero-price">
          <strong class="price" data-checkout-price>${esc(displayPrice)}</strong>
          <span class="pill" data-checkout-duration>${esc(displayTerm)}</span>
        </div>
        <p class="checkout-summary-copy">${esc(plan.summary || t("plans.summary_fallback", "购买后立即获得对应期限的软件使用权。"))}</p>
        <ul class="plan-features checkout-benefit-list">${publicPlanBenefits(plan, t, helpers.locale).map(item => `<li>${esc(item)}</li>`).join("")}</ul>
        ${deviceLine}
        <div class="notice subtle">
          ${esc(plan.purchase_type === "fixed_term"
            ? t("checkout.fixed_notice", "从成功收款时起算，不会自动扣款。")
            : t("checkout.perpetual_notice", "永久使用权益，维护与版本范围以套餐约定为准。"))}
          ${site.environment === "sandbox" ? " " + esc(t("checkout.test_notice", "当前为测试收款，不会真实扣款。")) : ""}
        </div>
        <p class="checkout-back-link"><a href="#/product/${encodeURIComponent(product.slug)}">← ${esc(t("common.back_product", "返回产品介绍"))}</a></p>
      </aside>
      <div class="card panel checkout-panel checkout-action-card">
        <h2>${esc(t("checkout.title", "确认购买"))}</h2>
        <form data-form="checkout" data-currency="${esc(plan.currency)}">
          <input type="hidden" name="product_id" value="${esc(product.id)}">
          <input type="hidden" name="product_slug" value="${esc(product.slug)}">
          <input type="hidden" name="plan_version_id" value="${esc(plan.version_id)}">
          <input type="hidden" name="environment" value="${esc(site.environment)}">
          <input type="hidden" name="idempotency_key" value="${key}">
          ${periodPicker}
          ${accountBlock}
          <label>${esc(t("checkout.provider", "支付渠道"))}
            <select name="provider" required>
              ${providers.map(p => `<option value="${esc(p)}">${esc(paymentNames[p] || p)}</option>`).join("")}
            </select>
          </label>
          ${providers.length > 0 ? `<div class="checkout-provider-badges" aria-hidden="true">${providers.map(p => `<span class="checkout-provider-chip"><img src="/assets/brands/${esc(p)}.png" width="22" height="22" alt="">${esc(paymentNames[p] || p)}</span>`).join("")}</div>` : ""}
          ${policyNotice(site, product, t("checkout.policy_note", "继续支付即表示你已阅读"))}
          <p class="form-error" role="alert" tabindex="-1"></p>
          <button type="submit" class="checkout-submit-button" ${providers.length ? "" : "disabled"}>${esc(submitLabel)}</button>
          ${providers.length ? "" : `<p class="hint checkout-submit-hint">${esc(t("checkout.unavailable", "该套餐暂未开放购买"))}</p>`}
        </form>
      </div>
    </section>`;
}
