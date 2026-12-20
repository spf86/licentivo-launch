// Run with Node and Playwright (or LAUNCH_PLAYWRIGHT pointing to playwright-core).
import assert from 'node:assert/strict';
import path from 'node:path';
import {createRequire} from 'node:module';

const {chromium} = createRequire(import.meta.url)(process.env.LAUNCH_PLAYWRIGHT || 'playwright');
const web = path.resolve(import.meta.dirname, '../internal/httpapi/web');
const origin = 'https://checkout.test';
const product = {slug: 'studio', name: 'Studio', id: 'p1', content: {}, downloads: []};
const plan = {
  version_id: 'v1', name: 'Plus', currency: 'USD', amount_minor: 1200,
  purchase_type: 'fixed_term', allow_purchase: true, max_devices: 2,
  purchase_options: [[1, 1200], [3, 3000], [6, 5400], [12, 9600]].map(
    ([periods, amount_minor]) => ({periods, amount_minor, enabled: true})),
};
const browser = await chromium.launch({channel: 'chrome', headless: true});
const errors = [], orders = [], logins = [], lookups = [];
let accepted = null, dropNext = false, failLookup = false;
let plans = [plan];
let signedIn = false, email = '', releaseOrder;
const pending = new Promise(resolve => {releaseOrder = resolve;});
try {
  const page = await browser.newPage({locale: 'en', viewport: {width: 390, height: 844}});
  page.setDefaultTimeout(6000);
  page.on('pageerror', error => errors.push(error.message));
  const dialogs = [];
  page.on('dialog', dialog => {dialogs.push(dialog.type()); return dialog.accept();});
  await page.route('**/*', async route => {
    const request = route.request(), url = new URL(request.url());
    if (url.origin !== origin) return route.abort();
    if (url.pathname === '/payment-review') return route.fulfill({contentType: 'text/html', body: 'Mock payment'});
    if (url.pathname.startsWith('/assets/')) {
      const file = path.resolve(web, url.pathname.slice(8));
      assert.ok(file.startsWith(web + path.sep));
      return route.fulfill({path: file});
    }
    if (request.isNavigationRequest()) return route.fulfill({path: path.join(web, 'index.html')});
    const send = data => route.fulfill({json: {data}});
    switch (url.pathname) {
      case '/api/v1/site':
        return send({installed: true, brand: {name: 'Demo'}, ui: {}, supported_locales: [], locale: 'en',
          products: [product], product, translation_ready: true, environment: 'sandbox', plans,
          payment_providers: ['stripe', 'paddle'], email_verification_required: true});
      case '/api/v1/me':
        return send({user: signedIn ? {id: 'u1', role: 'customer', verified: true, email} : null});
      case '/api/v1/auth/register':
        return send({ok: true});
      case '/api/v1/auth/login':
        email = request.postDataJSON().email;
        logins.push(email);
        signedIn = true;
        return send({ok: true});
      case '/api/v1/me/orders/search':
        lookups.push({key: url.searchParams.get('idempotency_key'), environment: url.searchParams.get('environment')});
        if (failLookup) return route.fulfill({status: 503, json: {error: {code: 'SERVICE_UNAVAILABLE'}}});
        return send({items: accepted ? [accepted] : [], total: accepted ? 1 : 0});
      case '/api/v1/me/refunds':
        return send([]);
      case '/api/v1/orders/o4':
        return send({...accepted, created_at: '2026-01-01T00:00:00Z'});
      case '/api/v1/orders':
        orders.push(request.postDataJSON());
        if (dropNext) {
          dropNext = false;
          return route.abort('connectionreset');
        }
        if (orders.length === 1) {
          await pending;
          return route.fulfill({status: 502, json: {error: {code: 'SERVICE_UNAVAILABLE'}}});
        }
        return send({id: 'o1', checkout_url: origin + '/payment-review'});
      default:
        return send({});
    }
  });

  await page.goto(origin + '/en/products/studio?preview=sandbox');
  await page.locator('[data-action="select-billing-period"][data-periods="12"]').click();
  const price = await page.locator('.price-amount').innerText();
  await page.locator('[data-action="begin-checkout"]').click();
  const selected = page.locator('input[name=purchase_periods]:checked');
  assert.equal(await selected.inputValue(), '12');
  assert.equal(await page.locator('[data-checkout-price]').innerText(), price);
  await page.locator('label:has([name=purchase_periods][value="3"])').click();
  await page.reload();
  assert.equal(await selected.inputValue(), '3');
  assert.equal(page.url(), origin + '/?preview=sandbox#/checkout/studio/v1/3');

  const field = page.locator('[name=auth_email]'), password = page.locator('[name=auth_password]');
  const provider = page.locator('select[name=provider]'), submit = page.locator('.checkout-submit-button');
  await provider.selectOption('paddle');
  await field.fill('first@example.test');
  for (const mode of ['login', 'register']) {
    await password.fill('Example-password-1');
    await page.locator('[data-action=checkout-auth-mode][data-mode="' + mode + '"]').click();
    assert.equal(await field.inputValue(), 'first@example.test');
    assert.equal(await password.inputValue(), '');
    assert.equal(await provider.inputValue(), 'paddle');
    assert.equal(await page.locator('.checkout-auth-box .notice').count(), 0);
  }
  await password.fill('Example-password-1');
  await submit.click();
  await page.locator('.checkout-auth-box .notice').waitFor();
  assert.equal(await password.inputValue(), '');
  assert.equal(await field.inputValue(), 'first@example.test');
  assert.equal(await selected.inputValue(), '3');
  assert.equal(await provider.inputValue(), 'paddle');
  assert.equal(orders.length, 0);
  await field.fill('second@example.test');
  await password.fill('Example-password-2');
  const started = page.waitForRequest(origin + '/api/v1/orders');
  await submit.click();
  await started;
  await page.locator('label:has([name=purchase_periods][value="1"])').click({force: true});
  const duringSubmit = await selected.inputValue();
  releaseOrder();
  await page.locator('.form-error').filter({hasText: /\S/}).waitFor();
  assert.equal(duringSubmit, '3', 'The displayed period must not change during an order request');
  assert.equal(await page.locator('.checkout-account-pill strong').innerText(), 'second@example.test');
  assert.equal(await password.count(), 0);
  assert.equal(page.url(), origin + '/?preview=sandbox#/checkout/studio/v1/3');
  await submit.click();
  await page.waitForURL(origin + '/payment-review');
  assert.deepEqual(logins, ['second@example.test']);
  assert.equal(orders.length, 2);
  assert.equal(orders[0].purchase_periods, 3);
  assert.equal(orders[0].provider, 'paddle');
  assert.equal(orders[0].environment, 'sandbox');
  assert.ok(orders[0].idempotency_key);
  assert.deepEqual(orders[1], orders[0]);
  for (const option of plan.purchase_options) {
    await page.goto(origin + '/en/products/studio?preview=sandbox');
    await page.locator('[data-action=select-billing-period][data-periods="' + option.periods + '"]').click();
    const expected = '$' + (option.amount_minor / 100).toFixed(2);
    assert.equal(await page.locator('.price-amount').innerText(), expected);
    await page.locator('[data-action=begin-checkout]').click();
    assert.equal(await selected.inputValue(), String(option.periods));
    assert.equal(await page.locator('[data-checkout-price]').innerText(), expected);
    await submit.click();
    await page.waitForURL(origin + '/payment-review');
    assert.equal(orders.at(-1).purchase_periods, option.periods);
  }
  assert.equal(orders.length, 2 + plan.purchase_options.length);
  assert.equal(lookups.length, 0);

  // A lost response may mean the server already created an order.
  const failed = page.locator('.form-error').filter({hasText: /\S/});
  const recovery = page.locator('.checkout-recovery a');
  const changeTerm = periods => page.locator('label:has([name=purchase_periods][value="' + periods + '"])').click();
  const loseResponse = async () => {
    await page.goto(origin + '/?preview=sandbox#/checkout/studio/v1/12');
    assert.equal(await selected.inputValue(), '12');
    await provider.selectOption('stripe');
    dropNext = true;
    await submit.click();
    await failed.waitFor();
    return orders.at(-1);
  };
  const original = await loseResponse(), submitted = orders.length;
  accepted = {id: 'o2', status: 'pending', amount_minor: 9600, currency: 'USD', plan_name: plan.name,
    product_id: product.id, plan_version_id: plan.version_id, purchase_periods: 12, environment: 'sandbox'};
  await page.reload();
  await changeTerm(3);
  await submit.click();
  await recovery.waitFor();
  assert.deepEqual(lookups.at(-1), {key: original.idempotency_key, environment: 'sandbox'});
  assert.match(await recovery.getAttribute('href'), /#\/order\/o2$/);
  assert.match(await recovery.innerText(), /1 year.*\$96\.00/);
  assert.equal(orders.length, submitted);
  await changeTerm(12);
  assert.equal(await recovery.count(), 0);
  await provider.selectOption('paddle');
  await submit.click();
  await recovery.waitFor();
  assert.equal(lookups.length, 2);
  assert.equal(orders.length, submitted);
  failLookup = true;
  await submit.click();
  await failed.waitFor();
  assert.equal(orders.length, submitted, 'An inconclusive lookup must not create a second order');
  failLookup = false;
  await provider.selectOption('stripe');
  await submit.click();
  await page.waitForURL(origin + '/payment-review');
  assert.deepEqual(orders.at(-1), original, 'Original terms must replay the original request after reload');

  // Without an accepted order, the changed request gets a fresh key.
  accepted = null;
  const missing = await loseResponse();
  await changeTerm(3);
  await submit.click();
  await page.waitForURL(origin + '/payment-review');
  assert.equal(lookups.at(-1).key, missing.idempotency_key);
  assert.notEqual(orders.at(-1).idempotency_key, missing.idempotency_key);
  assert.equal(orders.at(-1).purchase_periods, 3);
  const closed = await loseResponse();
  accepted = {id: 'o3', status: 'closed', product_id: product.id, plan_version_id: plan.version_id, environment: 'sandbox'};
  await provider.selectOption('paddle');
  await submit.click();
  await page.waitForURL(origin + '/payment-review');
  assert.equal(lookups.at(-1).key, closed.idempotency_key);
  assert.notEqual(orders.at(-1).idempotency_key, closed.idempotency_key);
  assert.equal(orders.at(-1).provider, 'paddle');

  await loseResponse();
  const beforeRecovery = orders.length;
  accepted = {...accepted, id: 'o4', status: 'paid', amount_minor: 9600, currency: 'USD',
    plan_name: plan.name, purchase_periods: 12};
  await changeTerm(3);
  await submit.click();
  await recovery.waitFor();
  dialogs.length = 0;
  await recovery.click();
  await page.waitForURL(origin + '/?preview=sandbox#/order/o4');
  await page.locator('form[data-form=refund-request]').waitFor();
  assert.match(await page.locator('main').innerText(), /\$96\.00/);
  assert.deepEqual(dialogs, [], 'Following the existing order must not prompt to discard a checkout');
  assert.equal(orders.length, beforeRecovery);

  plans = [plan, {...plan, name: 'Short', version_id: 'v2',
    purchase_options: plan.purchase_options.map(opt => ({...opt, enabled: opt.periods <= 3}))}];
  await page.goto(origin + '/en/products/studio?preview=sandbox');
  const short = page.locator('.public-plan-card').filter({hasText: 'Short'});
  const limit = short.locator('.plan-term-limit');
  const selectTerm = periods => page.locator('.billing-switcher [data-periods="' + periods + '"]').click();
  await short.waitFor();
  assert.equal(await limit.count(), 0);
  await selectTerm(12);
  assert.equal(await limit.innerText(), 'Up to 3 months per purchase');
  assert.equal(await page.locator('.plan-term-limit').count(), 1);
  assert.equal(await short.locator('.price-amount').innerText(), '$30.00');
  assert.equal(await short.locator('.plan-cta').getAttribute('aria-describedby'), await limit.getAttribute('id'));
  await selectTerm(3);
  assert.equal(await limit.count(), 0);
  await selectTerm(1);
  assert.equal(await limit.count(), 0);
  await selectTerm(6);
  await limit.waitFor();
  await short.locator('.plan-cta').click();
  assert.equal(await selected.inputValue(), '3');
  assert.equal(await page.locator('[data-checkout-price]').innerText(), '$30.00');
  await submit.click();
  await page.waitForURL(origin + '/payment-review');
  assert.equal(orders.at(-1).plan_version_id, 'v2');
  assert.equal(orders.at(-1).purchase_periods, 3);
  assert.deepEqual(errors, []);
  console.log('Checkout terms, plan limits, login, retry and recovery after a lost response passed');
} finally {
  releaseOrder();
  await browser.close();
}
