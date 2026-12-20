import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import {ERROR_LANGUAGES, ERROR_MESSAGES, ERROR_ALIASES, errorLanguage, localizeError} from "../internal/httpapi/web/error-messages.js";

const HAN = /[\u3400-\u9fff]/;

test("every interface language defines every canonical error message with intact placeholders", () => {
  const ids = Object.keys(ERROR_MESSAGES.en);
  assert.ok(ids.length >= 20);
  for (const language of ERROR_LANGUAGES) {
    const table = ERROR_MESSAGES[language];
    assert.ok(table, language);
    assert.deepEqual(Object.keys(table).sort(), [...ids].sort(), language);
    for (const id of ids) {
      assert.ok(table[id].trim(), `${language}:${id}`);
      assert.equal(table[id].includes("{seconds}"), id === "LOGIN_THROTTLED", `${language}:${id}`);
    }
    if (!["zh", "zh-TW", "ja"].includes(language)) {
      for (const id of ids) assert.ok(!HAN.test(table[id]), `untranslated Chinese in ${language}:${id}`);
    }
  }
  for (const target of Object.values(ERROR_ALIASES)) assert.ok(ERROR_MESSAGES.en[target], target);
});

test("Chinese keeps the specific server message while other languages get translations by code", () => {
  const failure = {code: "LOGIN_FAILED", message: "邮箱或密码不正确，或账号暂不可用", status: 401};
  assert.equal(localizeError(failure, "zh-CN"), failure.message);
  assert.equal(localizeError(failure, "en"), ERROR_MESSAGES.en.LOGIN_FAILED);
  assert.equal(localizeError(failure, "pt-BR"), ERROR_MESSAGES["pt-BR"].LOGIN_FAILED);
  assert.equal(localizeError(failure, "zh-TW"), ERROR_MESSAGES["zh-TW"].LOGIN_FAILED);
  assert.equal(localizeError({code: "QUOTE_EXPIRED", message: "报价已过期，请重新报价", status: 409}, "de"), ERROR_MESSAGES.de.REFRESH_AND_RETRY);
  assert.equal(localizeError({code: "LOGIN_THROTTLED", message: "登录失败次数过多，请在 30 秒后重试", status: 429, retryAfter: "30"}, "fr"), "Trop de tentatives de connexion échouées. Réessayez dans 30 secondes.");
  assert.match(localizeError({code: "NETWORK_ERROR", status: 0}, "zh-CN"), /无法连接服务器/);
});

test("unknown codes never show Chinese to other languages and keep the code for support", () => {
  const unknown = {code: "PAYMENT_CONFIG_INVALID", message: "支付配置无效", status: 400};
  assert.equal(localizeError(unknown, "en"), `${ERROR_MESSAGES.en.INVALID_INPUT} (PAYMENT_CONFIG_INVALID)`);
  assert.equal(localizeError({code: "X", message: "Page unavailable", status: 500}, "ar"), "Page unavailable");
  assert.equal(localizeError(unknown, "ja", text => (text === "支付配置无效" ? "支払い設定が無効です" : text)), "支払い設定が無効です");
  assert.equal(errorLanguage("ko"), "ko");
  assert.equal(errorLanguage("xx-YY"), "en");
});

test("browser requests route failures through the localizer", () => {
  const app = fs.readFileSync(new URL("../internal/httpapi/web/app.js", import.meta.url), "utf8");
  assert.match(app, /import\("\/assets\/error-messages\.js"\)/);
  assert.match(app, /retryAfter:response\.headers\.get\("Retry-After"\)/);
  assert.doesNotMatch(app, /empty\("政策尚未发布"/);
});
