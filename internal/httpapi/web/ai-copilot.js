import {operationID} from './operation-id.js';
import {aiApprovalScopes,aiTimeline,artifactCard,groupAIProviders} from './ai-workspace.js';
import {renderPolicyBody} from './policy-content.js';

const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const aiIcon=name=>`<img class="ai-ui-icon" src="/assets/icons/ai-${name}.svg" alt="" aria-hidden="true" width="18" height="18">`;
const statusNames={awaiting_confirmation:'待确认',queued:'排队中',running:'执行中',submitted:'已提交',completed:'已完成',failed:'失败',cancelled:'已取消',unknown:'待核对',expired:'已过期',paused:'可继续'};
const active=t=>['queued','running'].includes(t.status);
const pretty=value=>{try{return JSON.stringify(typeof value==='string'?JSON.parse(value):value,null,2)}catch{return String(value??'')}};

// Strict boundary: AI features and Copilot drawer are ONLY available to active
// administrators inside the #/admin workspace — never to customers, visitors,
// operations/support staff, or accounts awaiting initial password change.
export function canUseAdminAI(user,route=[]){
 return Boolean(user&&user.role==='admin'&&!user.password_change_required&&Array.isArray(route)&&route[0]==='admin');
}

const PAGE_METADATA={
 overview:{
  title:'经营概览',
  suggestions:[
   '检查当前建站进度（品牌、产品、文档、套餐、SEO、GEO）并列出下一步待办',
   '执行上线检查并汇总需要修复的配置项',
   '帮我规划新站初始化：品牌资料、首个软件产品、帮助文档与销售套餐',
   '汇总近 30 天销售、退款与订单状态',
  ],
 },
 product:{
  title:'品牌与产品',
  suggestions:[
   '帮我完善店铺品牌名称、标语、介绍与支持邮箱',
   '创建一个新的软件产品并配置核心功能亮点与系统要求',
   '为当前产品的 Windows 和 macOS 平台配置外部 HTTPS 安装包下载地址',
   '检查所有产品的介绍、SEO 与 GEO 完整度并补齐缺失项',
  ],
 },
 'product:seo':{
  title:'产品 SEO 设置',
  suggestions:[
   '为当前产品生成高转化率的 SEO 标题、页面描述与目标关键词',
   '同步优化当前产品的 SEO 与 GEO（llms.txt 摘要及结构化问答）',
   '检查当前产品各语言的搜索收录状态',
  ],
 },
 'product:geo':{
  title:'产品 GEO 设置',
  suggestions:[
   '为当前产品生成 AI 引用摘要、适用人群、关键事实清单与 4 条常见问答',
   '优化全站与当前产品的 GEO 设置，提升在 ChatGPT 与 Perplexity 中的引用准确度',
   '检查当前产品在 /llms.txt 和 /llms-full.txt 中的收录情况',
  ],
 },
 documents:{
  title:'文档管理',
  suggestions:[
   '为产品批量创建并发布“快速入门”“安装与离线激活”“常见问题”“故障排查” 4 篇文档',
   '检查各产品的帮助文档覆盖情况，补齐缺失的使用指南',
   '优化现有产品文档的结构、目录层级与文档 SEO 描述',
  ],
 },
 plans:{
  title:'销售套餐',
  suggestions:[
   '查询可用授权策略，为产品创建月付/季付/年付订阅套餐并发布到测试环境',
   '为产品创建一个永久授权销售套餐并绑定对应授权策略',
   '检查所有销售套餐的价格、购买期限与授权策略绑定状态',
  ],
 },
 'settings:seo':{
  title:'全站 SEO 设置',
  suggestions:[
   '优化全站首页 SEO 标题、描述、目标关键词与产品默认标题模板',
   '一键补齐整站与全部已发布产品的 SEO 和 GEO 配置',
   '检查哪些公开页面尚未设置独立 SEO 标题与描述',
  ],
 },
 'settings:geo':{
  title:'全站 GEO 设置',
  suggestions:[
   '生成全站 AI 权威品牌摘要、核心事实清单与购买授权常见问答 (FAQPage)',
   '一键配置全站与全部软件产品的 GEO 设置，完善 /llms.txt 与 /llms-full.txt',
   '检查当前 AI 爬虫访问策略与公开 Markdown 镜像状态',
  ],
 },
 'settings:policies':{
  title:'条款与政策',
  suggestions:[
   '根据当前店铺品牌与软件授权业务，起草并发布服务条款、退款政策与隐私政策',
   '检查三大店铺政策的发布状态与内容完整度',
  ],
 },
 sales:{
  title:'销售分析',
  suggestions:[
   '分析近 30 天净销售额、订单转化与支付渠道占比',
   '导出近 30 天销售账本 Excel 报表',
  ],
 },
 orders:{
  title:'订单管理',
  suggestions:[
   '查询待处理或需核对付款的订单并给出处理建议',
   '查看最近的正式环境已付款订单与授权同步状态',
  ],
 },
};

export function copilotPageContext(route=[],locale='zh-CN',root=globalThis.document){
 const tab=route[1]||'overview',sub=route[2]||'',third=route[3]||'';
 let key=tab,productID='';
 if(tab==='product'&&(sub==='seo'||sub==='geo')){key=`product:${sub}`;productID=third;}
 else if(tab==='product'&&sub==='edit'){productID=third;}
 else if(tab==='settings'&&sub){key=`settings:${sub}`;}
 if(tab==='documents'){
  const doc=root?.querySelector?.('[data-doc-context]')?.dataset;
  productID=doc?.productId||'';
  locale=doc?.contentLocale||locale;
 }else if((tab==='product'||tab==='settings')&&(sub==='seo'||sub==='geo')){
  locale=root?.querySelector?.(`[data-${sub}-locale]`)?.value||locale;
 }
 const meta=PAGE_METADATA[key]||PAGE_METADATA[tab]||PAGE_METADATA.overview;
 return {
  route:'/#/'+route.filter(Boolean).join('/'),
  page_title:meta.title,
  product_id:productID,
  locale,
  suggestions:meta.suggestions,
 };
}

function copilotTaskCard(t){
 const pending=t.status==='awaiting_confirmation';
 const badge=`<span class="ai-status ai-status-${esc(t.status)}">${esc(statusNames[t.status]||t.status)}</span>`;
 const actionTag=t.action?`<code class="ai-task-action-pill">${esc(t.action)}</code>`:'';
 const route=t.kind==='handoff'&&/^\/#\/admin\/[a-z-]+(?:\/[a-z-]+)?$/.test(t.input?.route||'')?`<a class="button secondary small" href="${esc(t.input.route)}">前往该设置页</a>`:'';
 const preview=t.kind==='operation'&&t.input?.arguments?`<details class="copilot-task-diff"><summary>查看变更参数</summary><pre data-user-content>${esc(pretty(t.input.arguments))}</pre></details>`:'';
 const plan=t.input?.plan?`<div class="ai-plan-outline"><strong>${esc(t.input.plan.title)}</strong><ol>${(t.input.plan.steps||[]).map(s=>`<li data-user-content>${esc(s.title)}</li>`).join('')}</ol></div>`:'';
 return `<article class="ai-task-card copilot-task-card" data-status="${esc(t.status)}"><header><div><strong>${esc(t.title)}</strong>${actionTag}</div>${badge}</header>${t.auto_approved?'<small class="ai-auto-receipt">已按本次授权自动审批</small>':''}${t.input?.summary?`<p data-user-content>${esc(t.input.summary)}</p>`:''}${plan}${preview}${route}${t.error?`<p class="form-error" role="alert">${esc(t.error)}</p>`:''}<div class="actions">${t.status==='paused'?`<button type="button" class="small" data-copilot-decision="continue" data-id="${esc(t.id)}">继续执行</button>`:''}${pending?`<button type="button" class="small" data-copilot-decision="${t.kind==='handoff'?'form_done':'confirm'}" data-id="${esc(t.id)}">${t.kind==='handoff'?'已完成页面操作':'确认执行'}</button><button type="button" class="small secondary" data-copilot-decision="cancel" data-id="${esc(t.id)}">取消</button>`:''}</div></article>`;
}

const STORAGE_OPEN_KEY='launch_admin_copilot_open';
const STORAGE_CONV_KEY='launch_admin_copilot_conv';

export function createAdminCopilot({api,getState,onMutated=()=>{},toast=()=>{}}){
 let drawer=null,isOpen=false,conversationID='',providers=[],detail=null,timer=0,loading=false,sending=false,planning=false,lastSignature='',pendingSubmission=null;
 const completedOps=new Set();
 try{
  isOpen=sessionStorage.getItem(STORAGE_OPEN_KEY)==='1';
  conversationID=sessionStorage.getItem(STORAGE_CONV_KEY)||'';
 }catch{}

 const persist=()=>{
  try{
   sessionStorage.setItem(STORAGE_OPEN_KEY,isOpen?'1':'0');
   if(conversationID)sessionStorage.setItem(STORAGE_CONV_KEY,conversationID);
   else sessionStorage.removeItem(STORAGE_CONV_KEY);
  }catch{}
 };

 function syncToggleButtons(visible){
  for(const btn of document.querySelectorAll('#console-copilot-toggle,[data-action="toggle-ai-copilot"]')){
   btn.hidden=!visible;
   btn.setAttribute('aria-expanded',String(Boolean(visible&&isOpen)));
   btn.classList.toggle('active',Boolean(visible&&isOpen));
  }
  document.body.classList.toggle('copilot-open',Boolean(visible&&isOpen));
 }

 function destroy(){
  clearTimeout(timer);timer=0;
  if(drawer){drawer.remove();drawer=null;}
  lastSignature='';detail=null;loading=false;sending=false;
  document.body.classList.remove('copilot-open');
  syncToggleButtons(false);
 }

 const workingTask=()=>detail?.tasks?.find(t=>['chat','planning','plan'].includes(t.kind)&&['queued','running'].includes(t.status));
 const submissionKey=payload=>{const sig=JSON.stringify(payload);if(!pendingSubmission||pendingSubmission.signature!==sig)pendingSubmission={signature:sig,key:operationID()};return pendingSubmission.key;};

 function ensureDrawer(){
  if(drawer?.isConnected)return drawer;
  drawer=document.createElement('aside');
  drawer.id='copilot-drawer';
  drawer.className='copilot-drawer';
  drawer.setAttribute('aria-label','Launch AI 建站与管理副驾');
  drawer.innerHTML=`
   <header class="copilot-header">
    <div class="copilot-title"><span class="ai-avatar">${aiIcon('hubot')}</span><div><strong>AI 建站副驾</strong><small data-copilot-state>管理员专属</small></div></div>
    <div class="copilot-header-actions">
     <button type="button" class="secondary small" data-copilot-new title="新建对话">${aiIcon('plus')}</button>
     <a class="button secondary small" href="#/admin/ai-assistant" data-copilot-expand title="在全屏工作台打开">全屏</a>
     <button type="button" class="dialog-close" data-copilot-close aria-label="收起 AI 副驾">×</button>
    </div>
   </header>
   <div class="copilot-context-bar"><span class="pill" data-copilot-context-chip>当前页面</span><button type="button" class="text-link small" data-copilot-refresh-page hidden>刷新页面数据</button></div>
   <div class="copilot-messages" data-copilot-messages aria-live="polite"></div>
   <form class="copilot-composer" data-copilot-form>
    <details class="ai-approval-options copilot-approval" data-copilot-approval>
     <summary>本次自动审批</summary>
     <fieldset>
      <legend>勾选本条指令允许自动执行的操作（套餐正式发布与退款除外）</legend>
      ${aiApprovalScopes.map(s=>`<label title="${esc(s.description)}"><input type="checkbox" value="${esc(s.id)}">${esc(s.shortLabel)}</label>`).join('')}
     </fieldset>
    </details>
    <textarea name="prompt" rows="3" maxlength="16000" placeholder="直接描述建站或运营目标，例如：帮我创建产品、文档、套餐并配置 SEO 与 GEO…"></textarea>
    <p class="form-error" data-copilot-error role="alert"></p>
    <div class="copilot-tools">
     <select name="service" aria-label="选择 AI 服务"></select>
     <select name="model" aria-label="选择模型"></select>
     <button type="button" class="secondary small" data-copilot-plan aria-pressed="false" title="先生成分步执行计划">规划</button>
     <button type="button" class="secondary small" data-copilot-stop hidden>停止</button>
     <button type="submit" class="small" data-copilot-send>发送</button>
    </div>
   </form>`;
  document.body.appendChild(drawer);
  bindDrawerEvents();
  return drawer;
 }

 function updateContextBar(){
  if(!drawer)return;
  const st=getState();
  const ctx=copilotPageContext(st.route,st.locale);
  const chip=drawer.querySelector('[data-copilot-context-chip]');
  if(chip){
   const product=st.route[1]==='documents'?document.querySelector('[data-doc-context]')?.dataset.productName:'';
   chip.textContent=[ctx.page_title,product,ctx.locale].filter(Boolean).join(' · ');
  }
  const expand=drawer.querySelector('[data-copilot-expand]');
  if(expand)expand.href=conversationID?`#/admin/ai-assistant/${encodeURIComponent(conversationID)}`:'#/admin/ai-assistant';
 }

 function updateProviderControls(){
  if(!drawer)return;
  const form=drawer.querySelector('[data-copilot-form]');
  const groups=groupAIProviders(providers,'chat');
  const serviceSel=form.elements.service,modelSel=form.elements.model;
  const currentGroup=groups.find(g=>g.id===serviceSel.value)||groups.find(g=>g.id===detail?.conversation?.provider_id)||groups[0];
  const sHTML=groups.length?groups.map(g=>`<option value="${esc(g.id)}" ${g.id===currentGroup?.id?'selected':''}>${esc(g.name)}</option>`).join(''):'<option value="">未配置聊天模型</option>';
  if(serviceSel._lastHTML!==sHTML){serviceSel.innerHTML=sHTML;serviceSel._lastHTML=sHTML;}
  const chosen=currentGroup?.models.some(m=>m.id===modelSel.value)?modelSel.value:(currentGroup?.models.some(m=>m.id===detail?.conversation?.model)?detail.conversation.model:currentGroup?.model||'');
  const mHTML=currentGroup?currentGroup.models.map(m=>`<option value="${esc(m.id)}" ${m.id===chosen?'selected':''}>${esc(m.name||m.id)}</option>`).join(''):'<option value="">请先添加模型</option>';
  if(modelSel._lastHTML!==mHTML){modelSel.innerHTML=mHTML;modelSel._lastHTML=mHTML;}
  serviceSel.disabled=modelSel.disabled=!currentGroup;
  const busy=workingTask();
  form.querySelector('[data-copilot-stop]').hidden=!busy;
  form.querySelector('[data-copilot-plan]').disabled=Boolean(busy)||!currentGroup;
  const sendBtn=form.querySelector('[data-copilot-send]');
  sendBtn.disabled=sending||!currentGroup;
  sendBtn.textContent=busy?'补充':'发送';
 }

 function renderEmpty(){
  const st=getState();
  const ctx=copilotPageContext(st.route,st.locale);
  const hasModel=groupAIProviders(providers,'chat').length>0;
  if(!hasModel){
   return `<div class="copilot-empty"><p>尚未配置启用的聊天模型服务。</p><a class="button small" href="#/admin/ai-models">前往配置 AI 模型</a></div>`;
  }
  return `<div class="copilot-empty"><p class="hint">可协助完成品牌、产品、安装包、帮助文档、销售套餐、SEO 与 GEO (<code>llms.txt</code>) 等全套建站设置。</p><div class="ai-suggestions copilot-suggestions">${ctx.suggestions.map(text=>`<button type="button" data-copilot-suggestion="${esc(text)}"><span>${esc(text)}</span></button>`).join('')}</div></div>`;
 }

 async function reload(){
  if(!drawer||!isOpen||loading)return;
  const st=getState();
  if(!canUseAdminAI(st.user,st.route)){destroy();return;}
  loading=true;
  try{
   if(!providers.length){
    providers=await api('/admin/ai/providers');
    if(!conversationID){
     const list=await api('/admin/ai/conversations');
     if(list.length){conversationID=list[0].id;persist();}
    }
   }
   updateContextBar();
   const box=drawer.querySelector('[data-copilot-messages]');
   if(conversationID){
    try{
     detail=await api('/admin/ai/conversations/'+encodeURIComponent(conversationID));
    }catch(err){
     if(err.status===404){conversationID='';detail=null;persist();}else throw err;
    }
   }
   if(detail){
    let newlyCompleted=false;
    for(const t of detail.tasks||[]){
     if(t.kind==='operation'&&t.status==='completed'&&!completedOps.has(t.id)){
      if(lastSignature)newlyCompleted=true;
      completedOps.add(t.id);
     }
    }
    if(newlyCompleted){
     const refreshBtn=drawer.querySelector('[data-copilot-refresh-page]');
     if(refreshBtn)refreshBtn.hidden=false;
    }
    const sig=JSON.stringify(detail);
    if(sig!==lastSignature){
     const atBottom=box.scrollHeight-box.scrollTop-box.clientHeight<80;
     const timeline=aiTimeline(detail);
     box.innerHTML=timeline.length?timeline.map(({kind,value:m})=>{
      if(kind==='task')return copilotTaskCard(m);
      if(kind==='artifact')return artifactCard(m);
      if(m.role==='context'||m.role==='memory')return `<div class="ai-context-note">${esc(m.content)}</div>`;
      if(m.role==='tool')return '';
      return `<article class="ai-message ai-message-${esc(m.role)}"><div class="ai-message-author">${m.role==='user'?'你':m.role==='error'?'提示':'Launch AI'}</div><div class="ai-message-text" data-user-content>${m.role==='assistant'?renderPolicyBody(m.content):esc(m.content)}</div></article>`;
     }).join(''):renderEmpty();
     if(atBottom||!lastSignature)box.scrollTop=box.scrollHeight;
     lastSignature=sig;
    }
    const busy=(detail.tasks||[]).some(t=>active(t));
    drawer.querySelector('[data-copilot-state]').textContent=busy?'正在处理…':'准备就绪';
   }else if(box){
    box.innerHTML=renderEmpty();
    drawer.querySelector('[data-copilot-state]').textContent='准备就绪';
   }
   updateProviderControls();
  }catch(err){
   const stateEl=drawer?.querySelector('[data-copilot-state]');
   if(stateEl)stateEl.textContent='等待重试…';
  }finally{
   loading=false;
  }
 }

 function schedulePoll(){
  clearTimeout(timer);
  if(!isOpen||!drawer)return;
  timer=setTimeout(async()=>{
   if(!document.hidden)await reload();
   schedulePoll();
  },3500);
 }

 function bindDrawerEvents(){
  const form=drawer.querySelector('[data-copilot-form]');
  const errEl=drawer.querySelector('[data-copilot-error]');
  const showErr=e=>{errEl.textContent=e.message||String(e);};

  drawer.addEventListener('click',async event=>{
   const closeBtn=event.target.closest('[data-copilot-close]');
   if(closeBtn){close();return;}
   const refreshBtn=event.target.closest('[data-copilot-refresh-page]');
   if(refreshBtn){refreshBtn.hidden=true;onMutated();return;}
   const sug=event.target.closest('[data-copilot-suggestion]');
   if(sug){form.elements.prompt.value=sug.dataset.copilotSuggestion;form.elements.prompt.focus();return;}
   const newBtn=event.target.closest('[data-copilot-new]');
   if(newBtn){
    newBtn.disabled=true;errEl.textContent='';
    try{
     const groups=groupAIProviders(providers,'chat');
     if(!groups.length)return;
     const c=await api('/admin/ai/conversations','POST',{provider_id:form.elements.service.value||groups[0].id});
     conversationID=c.id;detail=null;lastSignature='';persist();updateContextBar();await reload();
    }catch(e){showErr(e);}finally{newBtn.disabled=false;}
    return;
   }
   const planBtn=event.target.closest('[data-copilot-plan]');
   if(planBtn){
    planning=!planning;
    planBtn.setAttribute('aria-pressed',String(planning));
    planBtn.classList.toggle('ai-plan-selected',planning);
    form.elements.prompt.focus();
    return;
   }
   const stopBtn=event.target.closest('[data-copilot-stop]');
   if(stopBtn){
    const task=workingTask();if(!task)return;
    stopBtn.disabled=true;
    try{await api('/admin/ai/tasks/'+encodeURIComponent(task.id)+'/decision','POST',{decision:'stop'});toast('已请求停止当前任务');await reload();}
    catch(e){showErr(e);}finally{stopBtn.disabled=false;}
    return;
   }
   const decBtn=event.target.closest('[data-copilot-decision]');
   if(decBtn){
    decBtn.disabled=true;errEl.textContent='';
    try{
     const decision=decBtn.dataset.copilotDecision;
     await api('/admin/ai/tasks/'+encodeURIComponent(decBtn.dataset.id)+'/decision','POST',{decision});
     toast(decision==='confirm'?'已确认执行变更':decision==='form_done'?'已反馈操作完成，继续执行':decision==='continue'?'继续执行任务':'已取消该任务');
     await reload();
    }catch(e){showErr(e);}finally{if(decBtn.isConnected)decBtn.disabled=false;}
   }
  });

  form.elements.service.addEventListener('change',()=>updateProviderControls());
  form.elements.prompt.addEventListener('keydown',event=>{
   if(event.key==='Enter'&&!event.shiftKey&&!event.isComposing&&event.keyCode!==229){
    event.preventDefault();
    if(!form.querySelector('[data-copilot-send]').disabled)form.requestSubmit();
   }
  });

  form.addEventListener('submit',async event=>{
   event.preventDefault();
   if(sending)return;
   const content=form.elements.prompt.value.trim();
   if(!content)return;
   sending=true;errEl.textContent='';updateProviderControls();
   try{
    if(!conversationID){
     const c=await api('/admin/ai/conversations','POST',{provider_id:form.elements.service.value});
     conversationID=c.id;persist();updateContextBar();
    }
    if(workingTask()){
     const payload={content};
     payload.request_key=submissionKey(payload);
     await api(`/admin/ai/conversations/${encodeURIComponent(conversationID)}/steer`,'POST',payload);
    }else{
     const st=getState();
     const ctx=copilotPageContext(st.route,st.locale);
     const scopes=[...form.querySelectorAll('[data-copilot-approval] input:checked')].map(i=>i.value);
     const payload={
      content,
      provider_id:form.elements.service.value,
      model:form.elements.model.value,
      planning,
      auto_approve:scopes,
      ui_context:{route:ctx.route,page_title:ctx.page_title,product_id:ctx.product_id,locale:ctx.locale},
     };
     payload.request_key=submissionKey(payload);
     await api(`/admin/ai/conversations/${encodeURIComponent(conversationID)}/messages`,'POST',payload);
    }
    pendingSubmission=null;
    form.elements.prompt.value='';
    form.querySelectorAll('[data-copilot-approval] input').forEach(i=>{i.checked=false;});
    form.querySelector('[data-copilot-approval]').open=false;
    await reload();
   }catch(e){showErr(e);}finally{sending=false;updateProviderControls();}
  });
 }

 function open(){
  const st=getState();
  if(!canUseAdminAI(st.user,st.route))return;
  if(st.route[1]==='ai-assistant'){
   document.getElementById('ai-prompt')?.focus();
   return;
  }
  isOpen=true;persist();
  ensureDrawer();
  drawer.hidden=false;
  syncToggleButtons(true);
  updateContextBar();
  void reload();
  schedulePoll();
  drawer.querySelector('textarea[name="prompt"]')?.focus();
 }

 function close(){
  isOpen=false;persist();
  clearTimeout(timer);timer=0;
  if(drawer)drawer.hidden=true;
  const st=getState();
  syncToggleButtons(canUseAdminAI(st.user,st.route)&&st.route[1]!=='ai-assistant');
 }

 function toggle(){
  const st=getState();
  if(!canUseAdminAI(st.user,st.route))return;
  if(st.route[1]==='ai-assistant'){
   document.getElementById('ai-prompt')?.focus();
   return;
  }
  if(isOpen)close();else open();
 }

 function sync(){
  const st=getState();
  if(!canUseAdminAI(st.user,st.route)){
   destroy();
   return;
  }
  // Hide side drawer while inside the dedicated fullscreen AI assistant view.
  if(st.route[1]==='ai-assistant'){
   clearTimeout(timer);timer=0;
   if(drawer)drawer.hidden=true;
   document.body.classList.remove('copilot-open');
   const btn=document.getElementById('console-copilot-toggle');
   if(btn){btn.hidden=true;btn.setAttribute('aria-expanded','false');btn.classList.remove('active');}
   return;
  }
  syncToggleButtons(true);
  if(isOpen){
   ensureDrawer();
   drawer.hidden=false;
   updateContextBar();
   if(!lastSignature&&!loading)void reload();
   if(!timer)schedulePoll();
  }
 }

 document.addEventListener('keydown',event=>{
  if((event.ctrlKey||event.metaKey)&&!event.shiftKey&&!event.altKey&&event.key.toLowerCase()==='j'){
   const st=getState();
   if(!canUseAdminAI(st.user,st.route))return;
   event.preventDefault();
   toggle();
  }
 });

 return {open,close,toggle,sync,destroy};
}
