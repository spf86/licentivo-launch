import test from "node:test";
import assert from "node:assert/strict";
import {
  sanitizeScreenshotURL,
  validProductScreenshots,
  optionSavingsPercent,
  maxPeriodSavings,
  availableBillingPeriods,
  formatUploadProgress,
  resolvePlanOffer,
  devicePhrase,
  renderProductLanding,
  renderCheckoutPage,
} from "../internal/httpapi/web/storefront.js";
import {policyLinks, policyNotice} from "../internal/httpapi/web/policy-content.js";

const helpers = {
  t: (_key, fallback) => fallback,
  empty: (title, body) => `<div class="empty"><h2>${title}</h2><p>${body}</p></div>`,
  prose: text => String(text || ""),
  money: plan => `$${(plan.amount_minor / 100).toFixed(2)}`,
  moneyMinor: (_currency, minor) => `$${(minor / 100).toFixed(2)}`,
  term: () => "永久使用",
  periodLabel: periods => (periods === 12 ? "1 年" : periods === 1 ? "1 个月" : `${periods} 个月`),
  productVersionSummary: () => "Windows 2.1.0",
  productDocsStart: () => "quickstart",
  hasProductDownloads: () => true,
};

test("screenshots only accept bounded first-party image paths and escape captions", () => {
  assert.equal(sanitizeScreenshotURL("/api/v1/product-document-images/11111111-2222-4333-8444-555555555555"), "/api/v1/product-document-images/11111111-2222-4333-8444-555555555555");
  for (const unsafe of [
    "https://attacker.example/track.png",
    "javascript:alert(1)",
    "data:image/png;base64,AAAA",
    "/api/v1/product-document-images/../escape",
    "/api/v1/product-document-images/abc?x=1",
  ]) {
    assert.equal(sanitizeScreenshotURL(unsafe), "");
  }
  const product = {
    name: "Studio",
    slug: "studio",
    content: {
      screenshots: [
        {url: "https://evil.example/pixel.png", alt: "blocked"},
        {url: "/api/v1/product-document-images/shot-1", alt: '<img src=x onerror=alert(1)>'},
        {url: "/api/v1/product-document-images/shot-2", alt: "Timeline view"},
      ],
    },
  };
  const valid = validProductScreenshots(product);
  assert.equal(valid.length, 2);
  const html = renderProductLanding(
    {brand: {name: "Acme"}, product, plans: [], environment: "live", translation_ready: true},
    {screenshotIndex: 0},
    helpers,
  );
  assert.match(html, /class="hero has-showcase"/);
  assert.ok(!html.includes("evil.example"));
  assert.ok(!html.includes("<img src=x"));
  assert.match(html, /&lt;img src=x onerror=alert\(1\)&gt;/);
  assert.match(html, /role="tablist"/);
});

test("billing period switcher computes honest multi-month discounts and highlights featured plans", () => {
  const plans = [
    {
      version_id: "v-pro",
      name: "Pro",
      featured: true,
      currency: "USD",
      amount_minor: 1000,
      purchase_type: "fixed_term",
      purchase_options: [
        {periods: 1, amount_minor: 1000, enabled: true},
        {periods: 12, amount_minor: 9600, enabled: true},
      ],
      snapshot: {max_devices: 3, license_model: "node_locked"},
    },
    {
      version_id: "v-lifetime",
      name: "Lifetime",
      featured: false,
      currency: "USD",
      amount_minor: 19900,
      purchase_type: "perpetual",
      purchase_options: [],
      snapshot: {max_devices: 2, license_model: "node_locked"},
    },
  ];
  assert.deepEqual(availableBillingPeriods(plans), [1, 12]);
  assert.equal(optionSavingsPercent(plans[0], 1), 0);
  assert.equal(optionSavingsPercent(plans[0], 12), 20);

  const html = renderProductLanding(
    {
      brand: {name: "Acme"},
      product: {name: "Studio", slug: "studio", content: {}},
      plans,
      environment: "live",
      translation_ready: true,
    },
    {selectedPeriods: 12},
    helpers,
  );
  assert.match(html, /public-plan-card featured/);
  assert.match(html, /推荐套餐/);
  assert.match(html, /省 20%/);
  assert.match(html, /\$96\.00/);
  assert.match(html, /data-periods="12"/);
});

test("split checkout supports inline guest account creation, login toggle, and preselected period", () => {
  const site = {
    environment: "sandbox",
    email_verification_required: false,
    payment_providers: ["stripe"],
    policies: [],
    product: {id: "prod-1", name: "Studio", slug: "studio"},
    plans: [
      {
        version_id: "v-pro",
        name: "Pro",
        currency: "USD",
        amount_minor: 1000,
        purchase_type: "fixed_term",
        purchase_options: [
          {periods: 1, amount_minor: 1000, enabled: true},
          {periods: 12, amount_minor: 9600, enabled: true},
        ],
        snapshot: {max_devices: 3, license_model: "node_locked"},
      },
    ],
  };

  const guestHTML = renderCheckoutPage(
    {site, user: null, versionID: "v-pro", preferredPeriods: 12, authMode: "register"},
    helpers,
  );
  assert.match(guestHTML, /checkout-shell/);
  assert.match(guestHTML, /name="checkout_auth_mode" value="register"/);
  assert.match(guestHTML, /创建账号并前往支付/);
  assert.match(guestHTML, /value="12" data-amount="9600" checked/);

  const signedInHTML = renderCheckoutPage(
    {site, user: {email: "buyer@example.test", verified: true}, versionID: "v-pro", preferredPeriods: 1},
    helpers,
  );
  assert.ok(!signedInHTML.includes('name="auth_password"'));
  assert.match(signedInHTML, /buyer@example\.test/);
  assert.match(signedInHTML, />前往支付<\/button>/);

  const loginHTML = renderCheckoutPage({
    site, versionID: "v-pro", preferredPeriods: "12", authMode: "login", authEmail: 'buyer+"tag"@example.test',
  }, helpers);
  assert.match(loginHTML, /name="auth_email" type="email" value="buyer\+&quot;tag&quot;@example\.test"/);
  assert.match(loginHTML, /autocomplete="current-password"/);
  assert.doesNotMatch(loginHTML, /验证邮件会发送|name="auth_password"[^>]*value=/);
});

test("checkout never substitutes a different period for a stale or malformed link", () => {
  const plan = {
    version_id: "v1", name: "Pro", currency: "USD", purchase_type: "fixed_term", amount_minor: 1000,
    purchase_options: [
      {periods: 1, amount_minor: 1000, enabled: true},
      {periods: 6, amount_minor: 5600, enabled: false},
      {periods: 12, amount_minor: 9600, enabled: true},
    ],
  };
  const site = {product: {slug: "studio"}, plans: [plan], payment_providers: ["stripe"]};
  const checkout = preferredPeriods => renderCheckoutPage({site, versionID: "v1", preferredPeriods}, helpers);
  assert.match(checkout(), /value="1" data-amount="1000" checked/);
  assert.match(checkout("12"), /data-checkout-price>\$96\.00/);
  for (const term of ["6", "9", "0", "1e0", "12x", "-1"]) {
    assert.doesNotMatch(checkout(term), /data-form="checkout"/);
    assert.match(checkout(term), /#\/product\/studio/);
  }
  plan.allow_purchase = false;
  assert.doesNotMatch(checkout("12"), /data-form="checkout"/);
  plan.allow_purchase = true;
  plan.purchase_options.forEach(option => {option.enabled = false;});
  assert.doesNotMatch(checkout(), /data-form="checkout"/);
  plan.purchase_type = "perpetual";
  assert.match(checkout("1"), /type="hidden" name="purchase_periods" value="1"/);
  assert.doesNotMatch(checkout("12"), /data-form="checkout"/);
});

test("upload progress formatter reports bounded percentages and readable byte sizes", () => {
  const progress = formatUploadProgress("上传 Windows 安装包 · setup.exe", 52428800, 104857600);
  assert.equal(progress.percent, 50);
  assert.match(progress.detail, /50\.0 MB \/ 100\.0 MB · 50%/);
});

test("missing terms fall back to the closest offered term and English uses singular device units", () => {
  const plan = {
    purchase_type: "fixed_term",
    purchase_options: [
      {periods: 1, amount_minor: 1900, enabled: true},
      {periods: 3, amount_minor: 5400, enabled: true},
      {periods: 6, amount_minor: 10200, enabled: false},
      {periods: 12, amount_minor: 18200, enabled: true},
    ],
    snapshot: {max_devices: 1, license_model: "node_locked"},
  };
  assert.equal(resolvePlanOffer(plan, 6).periods, 3);
  assert.equal(resolvePlanOffer(plan, 10).periods, 12);
  assert.equal(resolvePlanOffer(plan, 0).periods, 1);
  const t = (_key, fallback) => (fallback === "台设备" ? "devices" : fallback);
  assert.equal(devicePhrase(plan, t, "en"), "1 device");
  assert.equal(devicePhrase({snapshot: {max_devices: 3}}, t, "en"), "3 devices");
  assert.equal(devicePhrase(plan, (_k, f) => f, "zh-CN"), "1 台设备");
});

test("policy footer titles can be localized and English notices avoid Chinese punctuation", () => {
  const titles = {terms: "Terms of service", refunds: "Refund policy", privacy: "Privacy policy"};
  const links = policyLinks({policies: []}, null, true, type => titles[type.key]);
  assert.deepEqual(links.map(link => link.title), ["Terms of service", "Refund policy", "Privacy policy"]);
  const site = {policies: [{key: "terms", title: "Terms", body: "x"}, {key: "privacy", title: "Privacy", body: "y"}]};
  const english = policyNotice(site, null, "By continuing with payment, you confirm that you have read");
  assert.ok(!/[、。]/.test(english));
  assert.match(english, /<\/a>, <a/);
  assert.match(policyNotice(site, null, "继续支付即表示你已阅读"), /、/);
});

test("screenshot captions keep complete Unicode characters through the 160 character boundary", () => {
  const alt = "图📷".repeat(80);
  const screenshots = [{url: "/api/v1/product-document-images/shot-1", alt: alt + "字"}];
  assert.equal(validProductScreenshots({content: {screenshots}})[0].alt, alt);
});

test("shared discounts exclude paused and preview offers and never promise a different card's savings", () => {
  const plan = (annual, extra = {}) => ({
    version_id: String(annual), name: "Studio", currency: "USD", purchase_type: "fixed_term",
    purchase_options: [
      {periods: 1, amount_minor: 1000, enabled: true},
      {periods: 12, amount_minor: annual, enabled: true},
    ], ...extra,
  });
  const plans = [plan(10800), plan(2400, {allow_purchase: false}), plan(1200, {preview_only: true})];
  const render = () => renderProductLanding({
    brand: {name: "Acme"}, product: {name: "Studio", slug: "studio", content: {}}, plans, environment: "live", translation_ready: true,
  }, {selectedPeriods: 12}, helpers);
  assert.deepEqual(availableBillingPeriods(plans.slice(1)), []);
  assert.equal(maxPeriodSavings(plans, 12), 10);
  assert.match(render(), /billing-save-chip">省 10%/);
  assert.doesNotMatch(render(), /省 (80|90)%/);
  plans.push(plan(9600));
  const mixed = render();
  assert.doesNotMatch(mixed, /billing-save-chip/);
  assert.match(mixed, /plan-savings-pill">省 10%/);
  assert.match(mixed, /plan-savings-pill">省 20%/);
});

test("landing keeps the first enabled price of each server-rendered card until a term is chosen", () => {
  const plan = {
    version_id: "m", name: "Monthly", currency: "USD", purchase_type: "fixed_term",
    purchase_options: [
      {periods: 1, amount_minor: 1299, enabled: true},
      {periods: 12, amount_minor: 12000, enabled: true},
    ],
  };
  const site = {brand: {name: "Acme"}, product: {name: "Studio", slug: "studio", content: {}}, plans: [plan],
    environment: "live", translation_ready: true};
  const render = () => renderProductLanding(site, {}, helpers);
  assert.match(render(), /aria-pressed="true"\s+data-action="select-billing-period" data-periods="1"/);
  assert.match(render(), /\$12\.99/);
  assert.doesNotMatch(render(), /\$120\.00/);
  site.plans.push({...plan, name: "Annual", version_id: "y", purchase_options: [
    {...plan.purchase_options[0], enabled: false}, plan.purchase_options[1],
  ]});
  const mixed = render();
  assert.doesNotMatch(mixed, /aria-pressed="true"/);
  assert.match(mixed, /\$12\.99/);
  assert.match(mixed, /\$120\.00/);
});

test("only purchasable cards below the selected term show their longest enabled term", () => {
  const makePlan = (name, periods, extra = {}) => ({
    version_id: name, name, currency: "USD", purchase_type: "fixed_term", allow_purchase: true,
    purchase_options: periods.map(months => ({periods: Math.abs(months), enabled: months > 0,
      amount_minor: Math.abs(months) * 1000})),
    ...extra,
  });
  const site = {
    brand: {name: "Acme"}, product: {name: "Studio", slug: "studio", content: {}},
    plans: [
      makePlan("Full", [1, 3, 6, 12]), makePlan("Short", [3, 1, -12]),
      makePlan("Monthly", [1]), makePlan("Paused", [1], {allow_purchase: false}),
      makePlan("Preview", [1], {preview_only: true}), makePlan("Empty", [-1, -3]),
      makePlan("Lifetime", [], {purchase_type: "perpetual", amount_minor: 4900}),
      makePlan("Gap", [1, 12]),
    ], environment: "live", translation_ready: true,
  };
  const render = selectedPeriods => renderProductLanding(site, {selectedPeriods}, helpers);
  const annual = render(12);
  assert.equal((annual.match(/class="plan-term-limit"/g) || []).length, 2);
  assert.match(annual, /最长可购 3 个月/);
  assert.match(annual, /最长可购 1 个月/);
  const short = annual.split("<h3>Short</h3>")[1].split("</article>")[0];
  assert.match(short, /\$30\.00/);
  assert.match(short, /data-periods="3"/);
  const limitID = short.match(/id="([^"]+)">最长可购 3 个月/)[1];
  assert.ok(short.includes(`aria-describedby="${limitID}"`));
  assert.doesNotMatch(render(1), /plan-term-limit/);
  assert.doesNotMatch(render(0), /plan-term-limit/);
  assert.doesNotMatch(render(3), /最长可购 3 个月/);
  // A missing intermediate term does not make the nearest term the maximum.
  assert.equal((render(6).match(/class="plan-term-limit"/g) || []).length, 2);
});
