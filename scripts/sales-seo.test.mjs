import test from 'node:test';
import assert from 'node:assert/strict';
import {salesCSV,salesCSVCell} from '../internal/httpapi/web/sales-analytics.js';
import {keywordList,seoPreview,seoKeywordExamples} from '../internal/httpapi/web/seo-settings.js';
import {geoLineList,geoFAQList,geoPreview} from '../internal/httpapi/web/geo-settings.js';

test('sales export escapes spreadsheet formulas and retains integer minor units',()=>{
 assert.equal(salesCSVCell('=HYPERLINK("https://invalid")'),'"\'=HYPERLINK(""https://invalid"")"');
 assert.equal(salesCSVCell(-1200),'"-1200"');
 const report={query:{from:'2026-11-01',to:'2026-11-05',time_zone:'UTC',currency:'USD',environment:'live'},metrics:{gross_minor:12345,net_minor:12000,orders:2,customers:1,average_minor:6172,refund_minor:345,reversal_minor:0},days:[],products:[{name:'=cmd()',orders:2,gross_minor:12345,net_minor:12000,refund_minor:345,reversal_minor:0}],plans:[],channels:[]};
 const csv=salesCSV(report);assert.ok(csv.includes('12345'));assert.ok(csv.includes("'=cmd()"));assert.ok(csv.includes('minor units'));
});

test('SEO previews and keyword examples follow the selected language',()=>{
 const locales=['zh-CN','en','ja','ko','de','fr','es','pt-BR','it','ru'];
 assert.equal(new Set(locales.map(seoKeywordExamples)).size,locales.length);
 assert.ok(seoKeywordExamples('ja').includes('ライセンス'));
 const view={locale:'ja',public_url:'https://store.example',brand:{name:'Shop'},defaults:{keywords:['日本向け']}};
 assert.deepEqual(seoPreview(view,{}).keywords,['日本向け']);
 assert.deepEqual(seoPreview(view,{keywords:['正規ライセンス']}).keywords,['正規ライセンス']);
 assert.equal(seoPreview(view,{}).url,'https://store.example/ja/');
});
test('SEO previews use per-page overrides then product and global defaults',()=>{
 const view={locale:'en',public_url:'https://store.example',brand:{name:'My Store',description:'Store description'},product:{name:'My App',slug:'my-app',content:{summary:'App summary'}},defaults:{product_title_template:'{product} | {brand}',description:'Fallback'}};
 const preview=seoPreview(view,{});assert.equal(preview.title,'My App | My Store');assert.equal(preview.description,'App summary');assert.equal(preview.url,'https://store.example/en/products/my-app');
 assert.equal(seoPreview(view,{title:'Custom',canonical_path:'/en/app'}).url,'https://store.example/en/app');
 assert.deepEqual(keywordList('export, reports， export\nsoftware'),['export','reports','software']);
});

test('saved GEO previews follow the generated index and draft previews omit excluded pages',()=>{
 const view={llms_preview:'Generated price and published pages',products:[
  {name:'Restricted',slug:'private-page',include_in_llms:true,excluded_reason:'noindex'},
  {name:'Fallback',slug:'fallback',include_in_llms:true,excluded_reason:'untranslated'},
  {name:'Visible',slug:'visible',include_in_llms:true},
 ]};
 assert.equal(geoPreview(view,{},true),view.llms_preview);
 assert.equal(geoPreview({...view,excluded_reason:'noindex'},{},true,'en'),'Indexing disabled for this language');
 const draft=geoPreview(view,{});
 assert.ok(draft.includes('Visible'));
 assert.doesNotMatch(draft,/Restricted|Fallback/);
});

test('GEO line lists, FAQs, and live llms.txt preview format site and product metadata cleanly',()=>{
 assert.deepEqual(geoLineList(' Fact A \n\nFact B\r\nFact A '),['Fact A','Fact B']);
 assert.deepEqual(geoFAQList([{question:' Q1 ',answer:' A1 '},{question:' ',answer:''}]),[{question:'Q1',answer:'A1'}]);
 const siteView={
  locale:'en',
  public_url:'https://store.example',
  brand:{name:'Acme Software',description:'Cross-platform developer tools'},
  products:[{id:'p1',name:'Acme Studio',slug:'acme-studio',include_in_llms:true},{id:'p2',name:'Hidden',slug:'hidden',include_in_llms:false}],
 };
 const siteLLMs=geoPreview(siteView,{
  markdown_mirrors:true,
  summary:'Official storefront for Acme Software with instant license activation.',
  facts:['Supports Windows, macOS, and Linux','Offline signed activation'],
  faqs:[{question:'How do I activate?',answer:'Sign in inside the app.'}],
  official_links:['https://github.com/acme'],
 });
 assert.ok(siteLLMs.includes('# Acme Software'));
 assert.ok(siteLLMs.includes('> Official storefront for Acme Software with instant license activation.'));
 assert.ok(siteLLMs.includes('[Acme Studio](https://store.example/en/products/acme-studio.md)'));
 assert.ok(!siteLLMs.includes('hidden'));
 assert.ok(siteLLMs.includes('https://store.example/llms-full.txt'));
 assert.ok(siteLLMs.includes('https://github.com/acme'));

 const prodLLMs=geoPreview({...siteView,site:{markdown_mirrors:true},product:{name:'Acme Studio',slug:'acme-studio',content:{summary:'Fast IDE'}}},{
  include_in_llms:true,
  application_category:'DeveloperApplication',
  target_audience:'Go and Rust developers',
  facts:['Zero-latency search'],
  faqs:[{question:'Does it work offline?',answer:'Yes, up to 30 days per lease.'}],
 });
 assert.ok(prodLLMs.includes('Category: DeveloperApplication'));
 assert.ok(prodLLMs.includes('Target audience: Go and Rust developers'));
 assert.ok(prodLLMs.includes('Does it work offline?'));
});
