import {icon} from './workspace.js';
const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const words={
 '全站 GEO':'Site GEO','管理面向 ChatGPT、Claude、Perplexity 与 AI 搜索的 llms.txt、Markdown 镜像、AI 爬虫与结构化问答。':'Configure llms.txt, Markdown mirrors, AI crawler access, and structured FAQs for ChatGPT, Claude, Perplexity, and AI search.','保存设置':'Save settings','保存 GEO':'Save GEO','产品':'Products','编辑产品':'Edit product','基本信息':'Basic information','安装包与文档':'Downloads & docs','销售套餐':'Sales plans','搜索优化':'Search optimization','生成式引擎 (GEO)':'Generative Engine (GEO)','传统搜索 (SEO)':'Search (SEO)','内容语言':'Content language','当前产品是草稿或已下架，公开页面不会展示。':'This product is a draft or archived; it is not publicly available.',
 '启用 /llms.txt 与 /llms-full.txt 索引':'Enable /llms.txt and /llms-full.txt indexes','启用公开页面 .md Markdown 镜像':'Enable .md Markdown mirrors for public pages','允许主流 AI 搜索与问答爬虫访问':'Allow mainstream AI search & answer crawlers','组织实体类型 (Schema.org)':'Organization entity type (Schema.org)','软件企业 (SoftwareCompany)':'SoftwareCompany','通用组织 (Organization)':'Organization','官方外部主页（每行一个 HTTPS 链接，用于 JSON-LD sameAs 与 llms.txt）':'Official external links (one HTTPS URL per line, used in JSON-LD sameAs and llms.txt)','AI 权威品牌摘要':'Authoritative brand summary for AI','用 1–2 句话客观说明品牌定位、核心软件与授权交付方式，优先展示在 llms.txt 顶部。':'Summarize your brand, software offerings, and license delivery in 1–2 factual sentences at the top of llms.txt.',
 '核心事实清单（每行一条）':'Key facts (one per line)','供大模型直接引用的客观事实，例如支持平台、离线授权规则、退款与支持响应机制。':'Objective facts for LLMs to cite directly, such as supported platforms, licensing model, or support policy.',
 '结构化问答 (FAQPage JSON-LD & llms.txt)':'Structured FAQs (FAQPage JSON-LD & llms.txt)','添加问答':'Add FAQ','移除':'Remove','问题':'Question','回答':'Answer','尚未添加问答。添加常见购买、安装或授权问题，可同时输出到 JSON-LD FAQPage 与 llms.txt。':'No FAQs yet. Add common purchasing, installation, or licensing questions to publish in both JSON-LD FAQPage and llms.txt.',
 '高级设置 · 按 AI 爬虫精细控制 (/robots.txt)':'Advanced: per-crawler access rules (/robots.txt)','取消勾选的爬虫将在 /robots.txt 中写入 Disallow: /。':'Unchecked crawlers receive Disallow: / in /robots.txt.',
 '收录到 /llms.txt、/llms-full.txt 与产品 .md 镜像':'Include in /llms.txt, /llms-full.txt, and product .md mirror','软件分类 (Schema.org applicationCategory)':'Software category (Schema.org applicationCategory)','适用人群与场景':'Target audience & use cases','例如：独立开发者、跨平台桌面软件团队与企业 IT':'e.g. Indie developers, desktop software teams, and enterprise IT','产品 AI 引用摘要':'Product summary for AI citation','留空时自动使用产品一句话介绍。':'Falls back to the product short description when left blank.','产品关键事实（每行一条）':'Key product facts (one per line)',
 'llms.txt 实时摘要预览':'Live llms.txt preview','保存后将同步更新 /llms.txt、/llms-full.txt、页面 JSON-LD 与 .md 镜像。':'Saving updates /llms.txt, /llms-full.txt, page JSON-LD, and .md mirrors immediately.',
 'GEO 配置检查':'GEO readiness checks','已开启 /llms.txt 与 /llms-full.txt':'/llms.txt and /llms-full.txt are enabled','尚未开启 /llms.txt 索引':'/llms.txt index is disabled','已启用公开页面 .md Markdown 镜像':'.md Markdown mirrors are enabled','尚未启用 .md Markdown 镜像':'.md Markdown mirrors are disabled','已填写 AI 权威摘要':'Authoritative AI summary is set','尚未填写 AI 摘要，将回退使用默认介绍':'No custom AI summary; store/product description will be used','已提供可引用核心事实':'Key citable facts are configured','可补充 2–5 条客观核心事实提升 AI 引用准确度':'Add 2–5 objective key facts to improve AI citation accuracy','已配置结构化 FAQ 问答':'Structured FAQs are configured','可添加常见问答生成 FAQPage 结构化数据':'Add FAQs to emit FAQPage structured data','允许主流 AI 爬虫抓取公开内容':'Mainstream AI crawlers are allowed','已屏蔽全部或部分 AI 爬虫':'All or selected AI crawlers are blocked',
 '公开 AI 发现端点':'Public AI discovery endpoints','产品 GEO 覆盖':'Product GEO coverage','已配置':'configured','管理各产品 GEO':'Manage product GEO','前往全站 GEO 设置':'Open site GEO settings','结构化数据':'Structured data','自动注入':'Auto-injected','保存成功':'Settings saved','正在加载 GEO 设置…':'Loading GEO settings…','已收录':'Included','已排除':'Excluded'
};
const exclusionReasons={disabled:'全站索引已关闭',unpublished:'产品尚未发布',noindex:'当前语言已设置不收录',untranslated:'当前语言的翻译尚未就绪',excluded:'已排除'};
Object.assign(words,{'全站索引已关闭':'Site index disabled','产品尚未发布':'Product not published','当前语言已设置不收录':'Indexing disabled for this language','当前语言的翻译尚未就绪':'Translation not ready for this language','已保存的索引':'Saved index','未保存的草稿预览':'Unsaved draft preview'});
export const geoTranslate=locale=>v=>!String(locale||'zh-CN').toLowerCase().startsWith('zh')?(words[v]||v):v;
export const geoLineList=value=>[...new Set(String(value||'').split(/\r?\n/).map(v=>v.trim()).filter(Boolean))];
export function geoFAQList(items){
 return (items||[]).map(item=>({question:String(item?.question||'').trim(),answer:String(item?.answer||'').trim()})).filter(item=>item.question||item.answer);
}
export function geoPreview(view,draft={},saved=false,locale='zh-CN'){
 if(saved){
  const reason=exclusionReasons[view?.excluded_reason];
  return reason?geoTranslate(locale)(reason):view?.llms_preview||'';
 }
 const brandName=(view?.brand?.name||'Licentivo Launch Store').trim();
 const product=view?.product;
 const localePath=String(view?.locale||'zh-CN').toLowerCase();
 const pub=String(view?.public_url||'').replace(/\/$/,'');
 const urlFor=p=>pub?pub+p:p;
 if(product){
  const summary=(draft.summary||product.content?.summary||'').trim();
  const facts=draft.facts||[];
  const faqs=draft.faqs||[];
  const lines=[`# ${product.name}`,''];
  if(summary)lines.push(`> ${summary}`,'');
  if(draft.target_audience)lines.push(`Target audience: ${draft.target_audience}`,'');
  lines.push(`- Page: ${urlFor('/'+localePath+'/products/'+encodeURIComponent(product.slug)+(view?.site?.markdown_mirrors?'.md':''))}`);
  lines.push(`- Category: ${draft.application_category||'SoftwareApplication'}`);
  lines.push(`- Included in llms.txt: ${draft.include_in_llms!==false?'yes':'no'}`,'');
  if(facts.length){lines.push('## Key facts','', ...facts.map(f=>`- ${f}`),'');}
  if(faqs.length){lines.push('## FAQ','', ...faqs.map(f=>`- **${f.question}**: ${f.answer}`),'');}
  return lines.join('\n').trim();
 }
 const summary=(draft.summary||view?.brand?.description||view?.brand?.tagline||'').trim();
 const facts=draft.facts||[];
 const faqs=draft.faqs||[];
 const mirrors=draft.markdown_mirrors!==false;
 const lines=[`# ${brandName}`,''];
 if(summary)lines.push(`> ${summary}`,'');
 if(facts.length){lines.push('## Key facts','', ...facts.map(f=>`- ${f}`),'');}
 const products=(view?.products||[]).filter(p=>p.include_in_llms!==false&&!p.excluded_reason);
 if(products.length){
  lines.push('## Products and pricing','');
  for(const p of products){
   lines.push(`- [${p.name}](${urlFor('/'+localePath+'/products/'+encodeURIComponent(p.slug)+(mirrors?'.md':''))})`);
  }
  lines.push('');
 }
 if(faqs.length){lines.push('## Frequently asked questions','', ...faqs.map(f=>`- **${f.question}**: ${f.answer}`),'');}
 lines.push('## Optional','',`- [Full technical and commercial reference](${urlFor('/llms-full.txt')})`,`- [Sitemap and available translations](${urlFor('/sitemap.xml')})`);
 for(const link of draft.official_links||[])lines.push(`- [Official link](${link})`);
 return lines.join('\n').trim();
}

const APP_CATEGORIES=[
 ['SoftwareApplication','通用桌面或云软件 (SoftwareApplication)'],
 ['DeveloperApplication','开发者工具 (DeveloperApplication)'],
 ['BusinessApplication','商业与办公软件 (BusinessApplication)'],
 ['DesignApplication','设计与创意软件 (DesignApplication)'],
 ['MultimediaApplication','音视频与多媒体 (MultimediaApplication)'],
 ['UtilitiesApplication','系统工具与效率 (UtilitiesApplication)'],
 ['SecurityApplication','安全与隐私工具 (SecurityApplication)'],
 ['EducationalApplication','教育与科研软件 (EducationalApplication)'],
];

export async function mountGEOSettings(root,{api,locale='zh-CN',productID='',confirmDiscardChanges=()=>true,onSaved=()=>{},toast=()=>{}}){
 if(!root)return;
 const tr=geoTranslate(locale);let view,contentLocale='',revision=0,faqs=[];
 async function load(next=''){
  const own=++revision;const q=new URLSearchParams();if(productID)q.set('product_id',productID);if(next)q.set('locale',next);
  root.setAttribute('aria-busy','true');
  try{
   const result=await api('/admin/geo?'+q);
   if(own!==revision||!root.isConnected)return;
   view=result;contentLocale=view.locale;
   faqs=(productID?view.product_locale?.faqs:view.site_locale?.faqs)||[];
   faqs=faqs.map(item=>({question:item.question||'',answer:item.answer||''}));
   render();
  }catch(error){
   if(own===revision)root.innerHTML=`<h2>${tr('生成式引擎 (GEO)')}</h2><p class="notice warning">${esc(error.message)}</p>`;
  }finally{
   if(own===revision)root.removeAttribute('aria-busy');
  }
 }
 function syncFAQsFromDOM(){
  const rows=[...root.querySelectorAll('[data-geo-faq-row]')];
  if(!rows.length&&!root.querySelector('[data-geo-faqs]'))return;
  faqs=rows.map(row=>({
   question:row.querySelector('[data-geo-faq-q]')?.value||'',
   answer:row.querySelector('[data-geo-faq-a]')?.value||''
  }));
 }
 function renderFAQRows(){
  const box=root.querySelector('[data-geo-faqs]');if(!box)return;
  if(!faqs.length){
   box.innerHTML=`<p class="hint">${tr('尚未添加问答。添加常见购买、安装或授权问题，可同时输出到 JSON-LD FAQPage 与 llms.txt。')}</p>`;
   return;
  }
  box.innerHTML=faqs.map((item,idx)=>`<div class="geo-faq-item" data-geo-faq-row="${idx}"><div class="geo-faq-head"><strong>#${idx+1}</strong><button type="button" class="small secondary" data-geo-remove-faq="${idx}">${tr('移除')}</button></div><label>${tr('问题')}<input type="text" data-geo-faq-q maxlength="240" value="${esc(item.question)}" placeholder="例如：购买后如何在多台设备上激活？"></label><label>${tr('回答')}<textarea data-geo-faq-a rows="3" maxlength="1200" placeholder="提供准确、可直接引用的官方解答">${esc(item.answer)}</textarea></label></div>`).join('');
 }
 function render(){
  const product=view.product,site=view.site,sLoc=view.site_locale||{},pSet=view.product_settings||{},pLoc=view.product_locale||{};
  const blocked=new Set(site.blocked_crawlers||[]);
  root.innerHTML=`${product?`<nav class="product-breadcrumb"><a href="#/admin/product">${tr('产品')}</a> / ${esc(product.name)} / ${tr('编辑产品')}</nav><div class="section-head"><div><h1>${tr('编辑产品')}</h1><p class="hint">${esc(product.name)}</p></div><button type="submit" form="geo-editor-form">${tr('保存 GEO')}</button></div><nav class="settings-tabs"><a href="#/admin/product/edit/${esc(product.id)}">${tr('基本信息')}</a><a href="#/admin/product/edit/${esc(product.id)}/3">${tr('安装包与文档')}</a><a href="#/admin/plans">${tr('销售套餐')}</a><a href="#/admin/product/seo/${esc(product.id)}">${tr('搜索优化')}</a><a href="#/admin/product/geo/${esc(product.id)}" aria-current="page">${tr('生成式引擎 (GEO)')}</a></nav>${product.status!=='published'?`<div class="notice warning">${tr('当前产品是草稿或已下架，公开页面不会展示。')}</div>`:''}`:`<div class="section-head"><div><h2>${tr('全站 GEO')}</h2><p class="hint">${tr('管理面向 ChatGPT、Claude、Perplexity 与 AI 搜索的 llms.txt、Markdown 镜像、AI 爬虫与结构化问答。')}</p></div><div class="actions"><a class="button secondary small" href="#/admin/settings/seo">${tr('传统搜索 (SEO)')}</a><button type="submit" form="geo-editor-form">${tr('保存设置')}</button></div></div>`}
  <div class="seo-language"><label>${tr('内容语言')}<select data-geo-locale>${view.locales.map(l=>`<option value="${esc(l.code)}" ${l.code===contentLocale?'selected':''}>${esc(l.name)}</option>`).join('')}</select></label></div>
  <div class="seo-layout"><form id="geo-editor-form" data-form="geo" novalidate><input type="hidden" name="locale" value="${esc(contentLocale)}">
  ${product?`
   <label class="check-option seo-index"><input type="checkbox" name="include_in_llms" ${pSet.include_in_llms!==false?'checked':''}>${tr('收录到 /llms.txt、/llms-full.txt 与产品 .md 镜像')}</label>
   <label>${tr('软件分类 (Schema.org applicationCategory)')}<select name="application_category">${APP_CATEGORIES.map(([val,label])=>`<option value="${val}" ${val===(pSet.application_category||'SoftwareApplication')?'selected':''}>${tr(label)}</option>`).join('')}</select></label>
   <label>${tr('适用人群与场景')}<input name="target_audience" maxlength="240" value="${esc(pLoc.target_audience||'')}" placeholder="${esc(tr('例如：独立开发者、跨平台桌面软件团队与企业 IT'))}"></label>
   <label>${tr('产品 AI 引用摘要')}<textarea name="summary" maxlength="600" rows="3">${esc(pLoc.summary||'')}</textarea></label><p class="field-help">${tr('留空时自动使用产品一句话介绍。')}</p>
   <label>${tr('产品关键事实（每行一条）')}<textarea name="facts" rows="5" placeholder="支持 Windows / macOS / Linux 离线签名激活&#10;付款后自动发放许可证并支持自助解绑设备">${esc((pLoc.facts||[]).join('\n'))}</textarea></label>
  `:`
   <label class="check-option seo-index"><input type="checkbox" name="enabled" ${site.enabled!==false?'checked':''}>${tr('启用 /llms.txt 与 /llms-full.txt 索引')}</label>
   <label class="check-option seo-index"><input type="checkbox" name="markdown_mirrors" ${site.markdown_mirrors!==false?'checked':''}>${tr('启用公开页面 .md Markdown 镜像')}</label>
   <label class="check-option seo-index"><input type="checkbox" name="allow_ai_crawlers" ${site.allow_ai_crawlers!==false?'checked':''}>${tr('允许主流 AI 搜索与问答爬虫访问')}</label>
   <label>${tr('组织实体类型 (Schema.org)')}<select name="entity_type"><option value="Organization" ${site.entity_type!=='SoftwareCompany'?'selected':''}>${tr('通用组织 (Organization)')}</option><option value="SoftwareCompany" ${site.entity_type==='SoftwareCompany'?'selected':''}>${tr('软件企业 (SoftwareCompany)')}</option></select></label>
   <label>${tr('AI 权威品牌摘要')}<textarea name="summary" maxlength="600" rows="3">${esc(sLoc.summary||'')}</textarea></label><p class="field-help">${tr('用 1–2 句话客观说明品牌定位、核心软件与授权交付方式，优先展示在 llms.txt 顶部。')}</p>
   <label>${tr('核心事实清单（每行一条）')}<textarea name="facts" rows="5" placeholder="官方正版直营商店，付款后即时交付软件授权&#10;支持客户中心自助管理激活设备与下载离线安装包">${esc((sLoc.facts||[]).join('\n'))}</textarea></label><p class="field-help">${tr('供大模型直接引用的客观事实，例如支持平台、离线授权规则、退款与支持响应机制。')}</p>
   <label>${tr('官方外部主页（每行一个 HTTPS 链接，用于 JSON-LD sameAs 与 llms.txt）')}<textarea name="official_links" rows="3" placeholder="https://github.com/your-org&#10;https://x.com/your-brand">${esc((site.official_links||[]).join('\n'))}</textarea></label>
   <details class="seo-advanced"><summary>${tr('高级设置 · 按 AI 爬虫精细控制 (/robots.txt)')}</summary><div><p class="field-help">${tr('取消勾选的爬虫将在 /robots.txt 中写入 Disallow: /。')}</p><div class="geo-crawler-grid">${(view.known_crawlers||[]).map(bot=>`<label class="check-option"><input type="checkbox" data-geo-crawler="${esc(bot)}" ${!blocked.has(bot)&&site.allow_ai_crawlers!==false?'checked':''} ${site.allow_ai_crawlers===false?'disabled':''}><code>${esc(bot)}</code></label>`).join('')}</div></div></details>
  `}
  <section class="geo-faq-section"><div class="section-head"><h3>${tr('结构化问答 (FAQPage JSON-LD & llms.txt)')}</h3><button type="button" class="small secondary" data-geo-add-faq>${tr('添加问答')}</button></div><div class="geo-faq-list" data-geo-faqs></div></section>
  <p class="form-error" role="alert" tabindex="-1"></p><p class="seo-save-status" role="status"></p>
  <div class="form-actions"><button type="submit">${tr(product?'保存 GEO':'保存设置')}</button>${!product?`<a href="#/admin/product">${tr('管理各产品 GEO')}</a>`:''}</div>
  </form>
  <aside class="seo-preview">
   <h2>${tr('llms.txt 实时摘要预览')}</h2>
   <p class="hint" data-geo-preview-state></p>
   <pre class="code geo-llms-preview" data-geo-preview-llms></pre>
   <p class="field-help">${tr('保存后将同步更新 /llms.txt、/llms-full.txt、页面 JSON-LD 与 .md 镜像。')}</p>
   <section class="seo-checks"><h2>${tr('GEO 配置检查')}</h2><div data-geo-checks></div></section>
   ${product?`<a href="#/admin/settings/geo">${tr('前往全站 GEO 设置')}</a>`:`
   <section><h3>${tr('公开 AI 发现端点')}</h3><div class="actions"><a class="button secondary small" href="/llms.txt" target="_blank" rel="noopener">/llms.txt ↗</a><a class="button secondary small" href="/llms-full.txt" target="_blank" rel="noopener">/llms-full.txt ↗</a><a class="button secondary small" href="/robots.txt" target="_blank" rel="noopener">/robots.txt ↗</a></div></section>
   <section><h3>${tr('产品 GEO 覆盖')}</h3><div class="seo-coverage"><p><span>${icon('box')}${tr('产品')}</span><a href="#/admin/product">${(view.products||[]).filter(x=>x.configured).length} / ${(view.products||[]).length} ${tr('已配置')}</a></p>${(view.products||[]).map(item=>`<p><span><a href="#/admin/product/geo/${esc(item.id)}">${esc(item.name)}</a></span><span class="pill ${item.include_in_llms&&!item.excluded_reason?'':'gray'}">${tr(exclusionReasons[item.excluded_reason]||(item.include_in_llms?'已收录':'已排除'))}</span></p>`).join('')}</div></section>
   <section><h3>${tr('结构化数据')} <span class="pill">${tr('自动注入')}</span></h3><p class="hint">Organization · WebSite · SoftwareApplication · FAQPage (@graph JSON-LD)</p></section>`}
  </aside></div>`;
  renderFAQRows();
  updatePreview(true);
 }
 function collectValues(){
  const form=root.querySelector('form[data-form="geo"]');if(!form)return {};
  syncFAQsFromDOM();
  const f=form.elements,cleanFAQs=geoFAQList(faqs);
  if(productID){
   return {
    include_in_llms:f.include_in_llms.checked,
    application_category:f.application_category.value,
    target_audience:f.target_audience.value.trim(),
    summary:f.summary.value.trim(),
    facts:geoLineList(f.facts.value),
    faqs:cleanFAQs,
   };
  }
  const allowAll=f.allow_ai_crawlers.checked;
  const blockedCrawlers=allowAll?[...root.querySelectorAll('[data-geo-crawler]')].filter(cb=>!cb.checked).map(cb=>cb.dataset.geoCrawler):[];
  return {
   enabled:f.enabled.checked,
   markdown_mirrors:f.markdown_mirrors.checked,
   allow_ai_crawlers:allowAll,
   blocked_crawlers:blockedCrawlers,
   entity_type:f.entity_type.value,
   official_links:geoLineList(f.official_links.value),
   summary:f.summary.value.trim(),
   facts:geoLineList(f.facts.value),
   faqs:cleanFAQs,
  };
 }
 function updatePreview(saved=false){
  if(!view)return;
  const draft=collectValues();
  const pre=root.querySelector('[data-geo-preview-llms]');
  const reason=exclusionReasons[view.excluded_reason];
  const label=root.querySelector('[data-geo-preview-state]');
  if(label)label.textContent=tr(saved?'已保存的索引':'未保存的草稿预览');
  if(pre)pre.textContent=geoPreview(view,draft,saved,locale);
  const checksEl=root.querySelector('[data-geo-checks]');
  if(checksEl){
   const checks=productID?[
    [draft.include_in_llms&&!(saved&&reason),'收录到 /llms.txt、/llms-full.txt 与产品 .md 镜像',saved&&reason||'已排除'],
    [!!draft.summary,'已填写 AI 权威摘要','尚未填写 AI 摘要，将回退使用默认介绍'],
    [draft.facts.length>0,'已提供可引用核心事实','可补充 2–5 条客观核心事实提升 AI 引用准确度'],
    [draft.faqs.length>0,'已配置结构化 FAQ 问答','可添加常见问答生成 FAQPage 结构化数据'],
   ]:[
    [draft.enabled,'已开启 /llms.txt 与 /llms-full.txt','尚未开启 /llms.txt 索引'],
    [draft.markdown_mirrors,'已启用公开页面 .md Markdown 镜像','尚未启用 .md Markdown 镜像'],
    [!!draft.summary,'已填写 AI 权威摘要','尚未填写 AI 摘要，将回退使用默认介绍'],
    [draft.facts.length>0,'已提供可引用核心事实','可补充 2–5 条客观核心事实提升 AI 引用准确度'],
    [draft.faqs.length>0,'已配置结构化 FAQ 问答','可添加常见问答生成 FAQPage 结构化数据'],
    [draft.allow_ai_crawlers&&draft.blocked_crawlers.length===0,'允许主流 AI 爬虫抓取公开内容','已屏蔽全部或部分 AI 爬虫'],
   ];
   checksEl.innerHTML=checks.map(([ok,yes,no])=>`<p class="${ok?'positive':'hint'}">${ok?icon('check-circle'):''} ${tr(ok?yes:no)}</p>`).join('');
  }
 }
 root.addEventListener('click',event=>{
  const addBtn=event.target.closest('[data-geo-add-faq]');
  if(addBtn){
   syncFAQsFromDOM();
   if(faqs.length>=12){toast('最多支持添加 12 条结构化问答');return;}
   faqs.push({question:'',answer:''});
   renderFAQRows();
   root.querySelector(`[data-geo-faq-row="${faqs.length-1}"] [data-geo-faq-q]`)?.focus();
   updatePreview();
   return;
  }
  const removeBtn=event.target.closest('[data-geo-remove-faq]');
  if(removeBtn){
   syncFAQsFromDOM();
   const idx=Number(removeBtn.dataset.geoRemoveFaq);
   if(idx>=0&&idx<faqs.length){faqs.splice(idx,1);renderFAQRows();updatePreview();}
  }
 });
 root.addEventListener('input',()=>{updatePreview();const status=root.querySelector('.seo-save-status');if(status)status.textContent='';});
 root.addEventListener('change',event=>{
  if(event.target.matches('[name="allow_ai_crawlers"]')){
   const allow=event.target.checked;
   root.querySelectorAll('[data-geo-crawler]').forEach(cb=>{cb.disabled=!allow;if(allow&&!(view.site.blocked_crawlers||[]).includes(cb.dataset.geoCrawler))cb.checked=true;});
  }
  if(!event.target.matches('[data-geo-locale]')){updatePreview();return;}
  if(!confirmDiscardChanges()){event.target.value=contentLocale;return;}
  load(event.target.value);
 });
 root.addEventListener('submit',async event=>{
  const form=event.target;if(!form.matches('form[data-form="geo"]'))return;
  event.preventDefault();event.stopPropagation();if(!form.reportValidity())return;
  const draft=collectValues();
  for(const item of draft.faqs){
   if(!item.question||!item.answer){
    const err=form.querySelector('.form-error');err.textContent='每条 FAQ 问答必须同时填写问题与回答';err.focus();return;
   }
  }
  const buttons=[...root.querySelectorAll('button[type="submit"]')],error=form.querySelector('.form-error');error.textContent='';buttons.forEach(b=>b.disabled=true);
  try{
   const payload=productID?{
    product_id:productID,
    locale:contentLocale,
    product:{include_in_llms:draft.include_in_llms,application_category:draft.application_category},
    product_locale:{summary:draft.summary,target_audience:draft.target_audience,facts:draft.facts,faqs:draft.faqs},
   }:{
    locale:contentLocale,
    site:{enabled:draft.enabled,allow_ai_crawlers:draft.allow_ai_crawlers,blocked_crawlers:draft.blocked_crawlers,markdown_mirrors:draft.markdown_mirrors,entity_type:draft.entity_type,official_links:draft.official_links},
    site_locale:{summary:draft.summary,facts:draft.facts,faqs:draft.faqs},
   };
   const targetRevision=revision;
   const saved=await api('/admin/geo','PUT',payload);
   if(targetRevision!==revision||!root.isConnected)return;
   view=saved;
   faqs=((productID?view.product_locale?.faqs:view.site_locale?.faqs)||[]).map(item=>({question:item.question||'',answer:item.answer||''}));
   renderFAQRows();
   updatePreview(true);
   onSaved(form);
   form.querySelector('.seo-save-status').textContent=tr('保存成功');
   toast(tr('保存成功'));
  }catch(e){error.textContent=e.message;error.focus();}finally{buttons.forEach(b=>b.disabled=false);}
 });
 root.innerHTML=`<p class="loading">${tr('正在加载 GEO 设置…')}</p>`;
 await load();
}
