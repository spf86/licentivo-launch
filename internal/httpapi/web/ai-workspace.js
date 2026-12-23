import {operationID} from './operation-id.js';
import {bindMemoryManager} from './ai-memory.js';
import {renderPolicyBody} from './policy-content.js';
const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const date=value=>value?new Date(value).toLocaleString(): '—';
const statusNames={awaiting_confirmation:'待确认',queued:'排队中',running:'执行中',submitted:'已提交',completed:'已完成',failed:'失败',cancelled:'已取消',unknown:'结果待核对',expired:'审批已过期',paused:'可继续'};
const kindNames={handoff:'后台操作',chat:'AI 对话',planning:'任务规划',plan:'计划执行',mcp:'MCP 调用',operation:'系统变更',image:'图片生成',video:'历史视频'};
const active=t=>['queued','running'].includes(t.status);
const status=t=>`<span class="ai-status ai-status-${esc(t.status)}">${esc(statusNames[t.status]||t.status)}</span>`;
const selectOptions=(items,value,label)=>items.map(item=>`<option value="${esc(item.id)}" ${item.id===value?'selected':''}>${esc(label(item))}</option>`).join('');
const pretty=value=>{try{return JSON.stringify(typeof value==='string'?JSON.parse(value):value,null,2)}catch{return String(value??'')}};
const aiIcon=name=>`<img class="ai-ui-icon" src="/assets/icons/ai-${name}.svg" alt="" aria-hidden="true" width="20" height="20">`;
export const aiApprovalScopes=[
 {id:'catalog_setup',label:'品牌、产品、下载与条款发布',shortLabel:'品牌、产品与条款发布',description:'自动执行品牌修改、新建或发布产品、下载项配置及条款保存与发布'},
 {id:'documents_publish',label:'批量创建、编辑并发布产品文档',shortLabel:'创建与发布文档',description:'自动执行文档创建、批量生成及发布（不含删除文档）'},
 {id:'plan_setup',label:'创建套餐草稿、绑定策略并发布测试预览',shortLabel:'套餐与测试预览',description:'自动保存销售套餐、绑定策略并发布到 sandbox 测试环境（正式环境仍需人工确认）'},
 {id:'seo',label:'保存全站及产品的 SEO 与 GEO (llms.txt) 设置',shortLabel:'SEO 与 GEO 设置',description:'自动保存搜索引擎优化及生成式引擎(GEO)设置'},
 {id:'product_drafts',label:'仅自动创建新产品草稿',shortLabel:'仅新产品草稿',description:'仅自动执行新建 draft 状态产品'},
 {id:'document_drafts',label:'仅自动创建或编辑文档草稿',shortLabel:'仅文档草稿',description:'仅自动保存未发布的文档草稿'},
];
export function mcpClientConfig(preset,endpoint,token='<连接令牌>'){
 const auth='Bearer '+token;
 if(preset==='claude-code')return JSON.stringify({mcpServers:{'licentivo-launch':{type:'http',url:endpoint,headers:{Authorization:auth}}}},null,2);
 if(preset==='cursor')return JSON.stringify({mcpServers:{'licentivo-launch':{url:endpoint,headers:{Authorization:auth}}}},null,2);
 if(preset==='codex')return `[mcp_servers.licentivo_launch]\nurl = ${JSON.stringify(endpoint)}\nhttp_headers = { Authorization = ${JSON.stringify(auth)} }`;
 return JSON.stringify({url:endpoint,headers:{Authorization:auth}},null,2);
}
export const aiPresets=[
 {id:'deepseek',name:'DeepSeek',protocol:'openai',capability:'chat',url:'https://api.deepseek.com/v1'},
 {id:'openai',name:'OpenAI',protocol:'openai',capability:'chat',url:'https://api.openai.com/v1'},
 {id:'claude',name:'Anthropic Claude',protocol:'anthropic',capability:'chat',url:'https://api.anthropic.com/v1'},
 {id:'qwen',name:'通义千问 / 百炼',protocol:'openai',capability:'chat',url:'https://dashscope.aliyuncs.com/compatible-mode/v1'},
 {id:'glm',name:'智谱 GLM',protocol:'openai',capability:'chat',url:'https://open.bigmodel.cn/api/paas/v4'},
 {id:'kimi',name:'Kimi / Moonshot',protocol:'openai',capability:'chat',url:'https://api.moonshot.cn/v1'},
 {id:'openai-image',name:'OpenAI 生图',protocol:'openai',capability:'image',url:'https://api.openai.com/v1'},
 {id:'wan-image',name:'百炼 Qwen-Image',protocol:'dashscope',capability:'image',url:'https://dashscope.aliyuncs.com/api/v1'},
 {id:'custom',name:'自定义兼容服务',protocol:'openai',capability:'chat',url:''},
];
export function groupAIProviders(providers,capability){
 return providers.filter(p=>p.enabled&&p.capability===capability).map(p=>({...p,models:p.models?.length?p.models:[{id:p.model,name:p.model}]}));
}
export function uploadCard(a){if(!/^\/api\/v1\/admin\/ai\/uploads\/[a-f0-9-]{36}$/.test(a.url||''))return '';return `<a class="ai-upload-chip" href="${esc(a.url)}" download data-user-content>${aiIcon('comment-discussion')}${esc(a.filename)}<small>${Math.ceil(a.size/1024)} KB</small></a>`}
export function messageUploadCard(file){
 if(!file.url)return `<span class="ai-upload-chip" data-user-content>${esc(file.filename)}<small>已过期</small></span>`;
 const chip=uploadCard(file);
 if(!chip||!file.id||file.url!=='/api/v1/admin/ai/uploads/'+file.id)return '';
 return `<span class="ai-upload-draft">${chip}<button type="button" class="text-link" data-ai-reuse-upload="${esc(file.id)}" aria-label="继续使用附件：${esc(file.filename)}">继续使用</button></span>`;
}
export function artifactCard(a){
 // Only first-party, authenticated artifact paths are allowed in media/links.
 if(!/^\/api\/v1\/admin\/ai\/artifacts\/[a-f0-9-]{36}$/.test(a.url||''))return '';
 const preview=['image/png','image/jpeg','image/webp'].includes(a.mime)?`<img src="${esc(a.url)}?preview=1" alt="${esc(a.filename)}" loading="lazy">`:a.mime==='video/mp4'?`<video src="${esc(a.url)}?preview=1" controls preload="metadata" aria-label="${esc(a.filename)}"></video>`:'';
 return `<article class="ai-artifact">${preview}<div><span class="ai-file-symbol" aria-hidden="true">↧</span><span><strong data-user-content>${esc(a.filename)}</strong><small>${Math.ceil(a.size/1024).toLocaleString()} KB · ${esc(a.filename.split('.').pop().toUpperCase())}</small></span><a class="button secondary small" href="${esc(a.url)}" download>下载</a></div></article>`;
}
function formStepLink(t){
 const route=t.input?.route;
 if(t.kind!=='handoff'||!/^\/#\/admin\/[a-z-]+(?:\/[a-z-]+)?$/.test(route||''))return '';
 return `<a class="button secondary small" href="${esc(route)}" target="_blank" rel="noopener">打开后台页面 ↗</a>`;
}
function taskCard(t){
 const pending=t.status==='awaiting_confirmation';
 const continuation=t.status==='paused'?`<p>${esc(t.result?.phase||'进度已保存')}</p><button type="button" data-ai-decision="continue" data-id="${esc(t.id)}">从已保存步骤继续</button>`:'';
 const approval=t.input?.auto_approve?.length&&!t.auto_approval_disabled&&(active(t)||['paused','awaiting_confirmation'].includes(t.status))?`<button type="button" class="text-link" data-ai-decision="disable_auto" data-id="${esc(t.id)}">关闭本次自动审批</button>`:'';
 const phase=t.result?.phase==='compacting'?'正在压缩上下文…':t.result?.phase==='approval'?'等待子任务处理，结束后自动继续':t.result?.phase==='continuing'?'已保存进度，正在继续':'';
 const actionTag=t.action?`<code class="ai-task-action-pill">${esc(t.action)}</code>`:'';
 const argPreview=t.kind==='operation'&&pending&&t.input?.arguments?`<details class="ai-task-inline-args"><summary>查看拟执行参数</summary><pre data-user-content>${esc(pretty(t.input.arguments))}</pre></details>`:'';
 return `<article class="ai-task-card" data-status="${esc(t.status)}" data-ai-task-card="${esc(t.id)}"><header><div><strong>${esc(t.title)}</strong>${actionTag}</div>${status(t)}</header>${t.auto_approved?'<small class="ai-auto-receipt">已按本次授权自动审批</small>':''}${formStepLink(t)}${phase?`<small>${phase}</small>`:''}${continuation}${approval}${t.input?.summary?`<p data-user-content>${esc(t.input.summary)}</p>`:''}${argPreview}${t.kind==='image'?`<p data-user-content>${esc(t.input?.prompt)}</p><small data-user-content>${esc(t.input?.model)} · ${t.input?.size||'1024x1024'}</small>`:''}${planMarkup(t)}${t.error?`<p class="form-error" role="alert">${esc(t.error)}</p>`:''}<div class="actions">${pending&&t.kind!=='handoff'?`<button type="button" class="small" data-ai-decision="confirm" data-id="${esc(t.id)}">确认执行</button>`:''}<button type="button" class="small secondary" data-ai-detail="${esc(t.id)}">${pending?(t.kind==='handoff'?'返回并反馈结果':'对比快照详情'):'查看详情'}</button>${pending?`<button type="button" class="small text-link" data-ai-decision="cancel" data-id="${esc(t.id)}">取消</button>`:t.status==='queued'?`<button type="button" class="small text-link" data-ai-decision="cancel" data-id="${esc(t.id)}">取消排队</button>`:''}</div></article>`;
}
// Use the tool receipt as the anchor. An update changes the card in place even
// when a follow-up message has the same timestamp.
export function aiTimeline({messages=[],tasks=[],artifacts=[]}){
 const after=new Map(),remaining=[];
 const anchorByReceipt=new Map(),first=new Map(),last=new Map();
 for(const m of messages){
  if(!first.has(m.task_id))first.set(m.task_id,m.id);
  last.set(m.task_id,m.id);
  if(m.role!=='tool')continue;
  const separator=m.content.indexOf('\n');
  if(separator<0)continue;
  const name=m.content.slice(0,separator);
  const field=['open_admin_form','propose_plan','propose_change'].includes(name)?'task_id':['generate_image','generate_excel','generate_word','generate_presentation','generate_sales_report','export_csv'].includes(name)?'id':'';
  if(!field)continue;
  try{
   const receipt=JSON.parse(m.content.slice(separator+1));
   if(typeof receipt?.[field]==='string')anchorByReceipt.set(receipt[field],m.id);
  }catch{/* Older releases may have stored a shortened trace. */}
 }
 function attach(kind,value,anchor){
  const entry={kind,value};
  if(!anchor){remaining.push(entry);return}
  if(!after.has(anchor))after.set(anchor,[]);
  after.get(anchor).push(entry);
 }
 for(const t of [...tasks].reverse()){
  if(['chat','planning'].includes(t.kind)&&!active(t)&&t.status!=='paused')continue;
  attach('task',t,anchorByReceipt.get(t.id)||first.get(t.parent_task_id)||first.get(t.id));
 }
 for(const a of artifacts)attach('artifact',a,anchorByReceipt.get(a.id)||last.get(a.task_id));
 return messages.flatMap(m=>[{kind:'message',value:m},...(after.get(m.id)||[])]).concat(remaining);
}
const planMarkup=t=>t.input?.plan?`<section class="ai-plan-outline"><h3>${esc(t.input.plan.title)}</h3><p data-user-content>${esc(t.input.plan.goal)}</p><ol>${t.input.plan.steps.map(s=>`<li data-user-content>${esc(s.title)}</li>`).join('')}</ol><p class="hint">确认后按计划执行。本次授权范围以外的操作会单独请求确认。</p></section>`:'';
const errorMarkup='<p class="form-error" data-ai-error role="alert" tabindex="-1"></p>';

export async function mountAI(root,{api,uploadAPI,tab='ai-assistant',conversationID='',toast=()=>{}}){
 root.classList.add('ai-page');
 let disposed=false,timer=null,loading=false,rows=[],providers=[],conversations=[],detail=null,modelEvents=null,scheduleEvents=null;
 const events=new AbortController();
 const stop=()=>{disposed=true;clearTimeout(timer);events.abort();modelEvents?.abort();scheduleEvents?.abort();for(const dialog of root.querySelectorAll('dialog[open]'))dialog.close()};
 const showError=error=>{if(disposed)return;const target=root.querySelector('[data-ai-error]');if(target){target.textContent=error.message||String(error);target.focus()}else toast(error.message||String(error))};
 const run=async(fn,button)=>{if(button)button.disabled=true;try{await fn()}catch(e){showError(e)}finally{if(button?.isConnected)button.disabled=false}};
 const navigate=id=>{location.hash=`/admin/ai-assistant${id?'/'+encodeURIComponent(id):''}`};
 const heading=(title,description,links='')=>`<nav class="ai-breadcrumb" aria-label="页面位置">${aiIcon('git-branch')}${tab==='ai-tasks'?'<span>AI 任务中心</span>':`<a href="#/admin/ai-tasks">AI 任务中心</a><span>/</span><span>${title}</span>`}</nav><header class="section-head ai-page-heading"><div class="ai-heading-main"><span class="ai-heading-icon">${aiIcon(tab==='ai-assistant'?'hubot':tab==='ai-models'?'gear':tab==='ai-schedules'?'clock':tab==='ai-operations'?'shield-check':tab==='ai-mcp'?'plug':'git-branch')}</span><div><h1>${title}</h1><p class="hint">${description}</p></div></div><div class="actions">${links}</div></header>`;
 const dialogMarkup=()=>'<dialog class="ai-detail-dialog" data-ai-dialog aria-labelledby="ai-detail-title"></dialog>';
 const renderDialog=async id=>{
  let t=rows.find(item=>item.id===id);if(!t)return;
  const current=await api('/admin/ai/tasks/'+encodeURIComponent(id));if(disposed)return;t=current.task;const files=current.artifacts;
  const dialog=root.querySelector('[data-ai-dialog]');if(!dialog)return;
  dialog.innerHTML=`<header><div><h2 id="ai-detail-title">${esc(t.title)}</h2>${status(t)}</div><button type="button" class="text-link" data-ai-close>关闭</button></header><p>${esc(kindNames[t.kind])} · ${date(t.created_at)}</p>${t.input?.summary?`<p data-user-content>${esc(t.input.summary)}</p>`:''}${t.error?`<p class="notice warning" role="alert">${esc(t.error)}</p>`:''}${t.remote_id?`<p>原服务商任务编号 <code data-user-content>${esc(t.remote_id)}</code></p>`:''}${planMarkup(t)}${t.kind==='operation'?`<div class="ai-change-grid"><section><h3>当前数据快照</h3><pre data-user-content>${esc(pretty(t.input?.before))}</pre></section><section><h3>拟执行：${esc(t.action)}</h3><pre data-user-content>${esc(pretty(t.input?.arguments))}</pre></section></div><p class="hint">执行前会重新检查数据；已变化的预览会被拒绝。未修改的字段请与当前数据核对。</p>`:`<details ${t.kind==='image'?'open':''}><summary>任务内容</summary><pre data-user-content>${esc(pretty(t.input))}</pre></details>`}${files.map(artifactCard).join('')}${t.status==='completed'?`<details><summary>执行结果</summary><pre data-user-content>${esc(pretty(t.result))}</pre></details>`:''}<footer class="actions">${t.status==='paused'?`<button type="button" data-ai-decision="continue" data-id="${esc(t.id)}">从已保存步骤继续</button>`:''}${formStepLink(t)}${t.status==='awaiting_confirmation'?`<button type="button" data-ai-decision="${t.kind==='handoff'?'form_done':'confirm'}" data-id="${esc(t.id)}">${t.kind==='handoff'?'我已在后台完成，继续任务':'确认执行'}</button><button type="button" class="secondary" data-ai-decision="cancel" data-id="${esc(t.id)}">取消任务</button>`:''}<button type="button" class="secondary" data-ai-close>关闭</button></footer>`;
  if(!dialog.open)dialog.showModal();
 };
 const decide=async(id,decision)=>{await api('/admin/ai/tasks/'+encodeURIComponent(id)+'/decision','POST',{decision});root.querySelector('[data-ai-dialog]')?.close();toast(({form_done:'已反馈页面操作完成，任务将继续',confirm:'任务已加入执行队列',continue:'任务将从已保存步骤继续',disable_auto:'已关闭本次自动审批'})[decision]||'任务已取消');await reload()};
 root.addEventListener('click',event=>{
  const b=event.target.closest('button');if(!b)return;
  if(b.hasAttribute('data-ai-close')){root.querySelector('[data-ai-dialog]').close();return}
  if(b.dataset.aiDetail)run(()=>renderDialog(b.dataset.aiDetail),b);
  if(b.dataset.aiDecision)run(()=>decide(b.dataset.id,b.dataset.aiDecision),b);
 },{signal:events.signal});
 let reload=async()=>{};
 try{
  if(tab==='ai-models'){await models();return stop}
  if(tab==='ai-schedules'){await schedules();return stop}
  if(tab==='ai-operations'){await operations();return stop}
  if(tab==='ai-mcp'){await mcp();return stop}
  if(tab==='ai-tasks'){await tasks();return stop}
  await chat();return stop;
 }catch(e){if(!root.querySelector('[data-ai-error]'))root.innerHTML=`<section class="card"><h1>页面暂未加载</h1><p class="form-error" role="alert">${esc(e.message)}</p><a href="#/admin/ai-assistant">返回 AI 助手</a></section>`;else showError(e);return stop}

 async function chat(){
  [providers,conversations]=await Promise.all([api('/admin/ai/providers'),api('/admin/ai/conversations')]);if(disposed)return;
  const chats=providers.filter(p=>p.enabled&&p.capability==='chat');
  const imageService=providers.find(p=>p.enabled&&p.capability==='image'),initialService=chats[0]||imageService;
  root.classList.add('ai-workspace');
  root.innerHTML=heading('AI 助手','查询经营数据、管理店铺、生成文件与创作素材',`<button type="button" class="secondary" data-ai-memory>长期记忆</button><a class="button secondary" href="#/admin/ai-tasks">任务中心</a><a class="button secondary" href="#/admin/ai-models">模型配置</a>`)+
  `<div class="ai-chat-layout"><aside class="ai-history" aria-label="AI 会话"><button type="button" data-ai-new ${initialService?'':'disabled'}>${aiIcon('plus')}新建对话</button><label class="ai-search">${aiIcon('search')}<span class="sr-only">搜索会话</span><input type="search" placeholder="搜索会话" data-ai-search></label><p class="hint">最近会话</p><nav>${conversations.map(c=>`<div class="ai-history-row" data-ai-history-title="${esc(c.title)}"><a href="#/admin/ai-assistant/${esc(c.id)}" ${c.id===conversationID?'aria-current="page"':''}>${aiIcon('comment-discussion')}<span data-user-content>${esc(c.title)}</span></a><button type="button" class="ai-history-menu" data-ai-conversation-menu="${esc(c.id)}" aria-label="管理会话：${esc(c.title)}">•••</button></div>`).join('')||'<p class="hint ai-history-empty">还没有会话</p>'}</nav><p class="ai-history-privacy">${aiIcon('shield-check')}会话仅当前账号可见</p></aside>
  <section class="ai-conversation" aria-label="AI 聊天"><header class="ai-conversation-heading"><span class="ai-avatar">${aiIcon('hubot')}</span><strong>Launch AI 助手</strong><small>按管理员权限操作</small><span class="ai-live-state" data-ai-state>准备就绪</span></header><div class="ai-messages" data-ai-messages aria-live="polite" aria-relevant="additions"></div>
  <form class="ai-composer" data-ai-chat><details class="ai-approval-options" data-ai-approval><summary>本次自动审批</summary><fieldset><legend>选择本条请求可自动执行的操作（套餐正式发布、退款与账号停用仍需人工确认）</legend>${aiApprovalScopes.map(s=>`<label title="${esc(s.description)}"><input type="checkbox" value="${esc(s.id)}">${esc(s.label)}</label>`).join('')}</fieldset></details><p class="ai-approval-state" data-ai-approval-state role="status" hidden></p><div class="ai-upload-list" data-ai-uploads></div><label class="sr-only" for="ai-prompt">发送给 AI 的消息</label><textarea id="ai-prompt" name="prompt" rows="3" maxlength="16000" placeholder="输入消息，或上传资料开始分析…"></textarea>${errorMarkup}<div class="ai-composer-tools"><button type="button" class="secondary ai-attach-button" data-ai-attach aria-label="上传附件" title="上传 PDF、Office、CSV、文本或图片；最多4个，每个8MB">${aiIcon('plus')}</button><input type="file" name="attachment" multiple hidden accept=".pdf,.docx,.xlsx,.pptx,.csv,.txt,.md,.json,.log,.xml,.yaml,.yml,.png,.jpg,.jpeg,.webp"><label class="ai-mode-select"><span class="sr-only">生成方式</span><select name="mode" aria-label="生成方式"><option value="chat">对话</option><option value="excel">Excel</option><option value="word">Word</option><option value="presentation">PPT</option><option value="image" ${imageService?'':'disabled'}>生成图片</option></select></label><label class="ai-service-select"><span class="sr-only">选择 AI 服务</span><select name="service" aria-label="选择 AI 服务"></select></label><label class="ai-provider-select"><span class="sr-only">选择模型</span><select name="provider" aria-label="选择模型"></select></label><button type="button" class="secondary" data-ai-plan aria-pressed="false">规划任务</button><button type="button" class="secondary" data-ai-stop hidden>停止</button><button type="submit" data-ai-send title="Enter 发送，Shift + Enter 换行" ${initialService?'':'disabled'}>${aiIcon('arrow-right')}发送</button></div><div class="ai-media-fields" data-ai-media-fields hidden><label>文件名<input name="filename" maxlength="100" value="创作素材"></label><label>图片尺寸<select name="size"><option value="1024x1024">正方形 · 1024 × 1024</option><option value="1536x1024">横图 · 1536 × 1024</option><option value="1024x1536">竖图 · 1024 × 1536</option></select></label></div></form></section></div>${dialogMarkup()}<dialog class="ai-conversation-dialog" data-ai-history-dialog><form data-ai-rename><header><h2>管理会话</h2><button type="button" class="text-link" data-ai-history-close>关闭</button></header><input name="id" type="hidden"><label>会话名称<input name="title" required maxlength="160"></label><div class="actions"><button type="submit">保存名称</button><button type="button" class="secondary" data-ai-archive>归档会话</button></div><p class="hint">归档后从最近会话中移除，并暂停该会话的定时任务。</p></form></dialog>`;
  bindMemoryManager(root,api,events.signal);
  const form=root.querySelector('[data-ai-chat]'),messages=root.querySelector('[data-ai-messages]');let sending=false,uploading=false,planning=false,lastSignature='',pendingSubmission=null,attachments=[];
  if(!chats.length&&imageService)form.elements.mode.value='image';
  const approvalPanel=form.querySelector('[data-ai-approval]');
  const scopeInputs=[...approvalPanel.querySelectorAll('input')];
  const approvalState=form.querySelector('[data-ai-approval-state]');
  const scopeLabels=Object.fromEntries(aiApprovalScopes.map(s=>[s.id,s.shortLabel]));
  function drawApproval(){
   const current=workingTask();
   const hidden=form.elements.mode.value==='image'||Boolean(current);
   approvalPanel.hidden=hidden;
   const scopes=current?(current.auto_approval_disabled?[]:(current.input?.auto_approve||[])):(hidden?[]:scopeInputs.filter(i=>i.checked).map(i=>i.value));
   approvalState.hidden=!scopes.length;
   approvalState.textContent=(current?'本次请求自动审批 · ':'下一条请求自动审批 · ')+scopes.map(k=>scopeLabels[k]).join('、');
  }
  approvalPanel.addEventListener('change',drawApproval);
  const workingTask=()=>detail?.tasks.find(t=>['chat','planning','plan'].includes(t.kind)&&['queued','running'].includes(t.status));
  const submissionKey=payload=>{const signature=JSON.stringify(payload);if(!pendingSubmission||pendingSubmission.signature!==signature)pendingSubmission={signature,key:operationID()};return pendingSubmission.key};
  let serviceOptionsHTML='',providerOptionsHTML='',sendButtonHTML='';
  const updateProviders=(selectedService='')=>{
   const cap=form.elements.mode.value==='image'?'image':'chat',old=form.elements.provider.value;
   const groups=groupAIProviders(providers,cap);
   const group=groups.find(g=>g.id===(selectedService||form.elements.service.value))||groups.find(g=>g.id===detail?.conversation?.provider_id)||groups[0];
   const nextServiceHTML=groups.length?selectOptions(groups,group?.id,g=>g.name):'<option value="">选择 AI 服务</option>';
   if(nextServiceHTML!==serviceOptionsHTML){form.elements.service.innerHTML=nextServiceHTML;serviceOptionsHTML=nextServiceHTML}
   else if(group&&form.elements.service.value!==group.id)form.elements.service.value=group.id;
   const chosen=group?.models.some(m=>m.id===old)?old:group?.models.some(m=>m.id===detail?.conversation?.model)?detail.conversation.model:group?.model;
   const nextProviderHTML=group?selectOptions(group.models,chosen,p=>p.name||p.id):'<option value="">选择模型</option>';
   if(nextProviderHTML!==providerOptionsHTML){form.elements.provider.innerHTML=nextProviderHTML;providerOptionsHTML=nextProviderHTML}
   else if(chosen&&form.elements.provider.value!==chosen)form.elements.provider.value=chosen;
   form.elements.service.disabled=form.elements.provider.disabled=!group;
   root.querySelector('[data-ai-media-fields]').hidden=cap==='chat';
   const busy=workingTask(),send=form.querySelector('[data-ai-send]');form.elements.prompt.readOnly=sending;send.disabled=sending||uploading||!form.elements.provider.value||Boolean(busy&&form.elements.mode.value!=='chat');
   const nextSendHTML=aiIcon('arrow-right')+(busy?'补充要求':'发送');if(nextSendHTML!==sendButtonHTML){send.innerHTML=nextSendHTML;sendButtonHTML=nextSendHTML}
   drawApproval();form.querySelector('[data-ai-stop]').hidden=!busy;form.querySelector('[data-ai-stop]').disabled=Boolean(busy?.cancel_requested);
   form.querySelector('[data-ai-plan]').disabled=Boolean(busy)||cap!=='chat';form.querySelector('[data-ai-attach]').disabled=sending||uploading||Boolean(busy)||cap!=='chat';
  };
  form.elements.mode.addEventListener('change',()=>updateProviders());form.elements.service.addEventListener('change',()=>updateProviders(form.elements.service.value));
  root.querySelector('[data-ai-new]').addEventListener('click',e=>run(async()=>{const c=await api('/admin/ai/conversations','POST',{provider_id:initialService?.id});navigate(c.id)},e.currentTarget));
  let historySearchTimer=0;
  root.querySelector('[data-ai-search]').addEventListener('input',e=>{const input=e.target;clearTimeout(historySearchTimer);historySearchTimer=setTimeout(()=>{if(!input.isConnected)return;const query=input.value.toLocaleLowerCase();for(const a of root.querySelectorAll('[data-ai-history-title]'))a.hidden=!a.dataset.aiHistoryTitle.toLocaleLowerCase().includes(query)},120)});
  root.addEventListener('click',e=>{const b=e.target.closest('[data-ai-suggestion]');if(b){form.elements.prompt.value=b.dataset.aiSuggestion;form.elements.prompt.focus()}},{signal:events.signal});
  const drawUploads=()=>{root.querySelector('[data-ai-uploads]').innerHTML=attachments.map(a=>`<span class="ai-upload-draft">${uploadCard(a)}<button type="button" class="text-link" data-ai-remove-upload="${esc(a.id)}" aria-label="移除附件：${esc(a.filename)}">×</button></span>`).join('');form.elements.prompt.required=attachments.length===0};drawUploads();
  root.querySelector('[data-ai-attach]').addEventListener('click',()=>form.elements.attachment.click());
  form.elements.attachment.addEventListener('change',()=>run(async()=>{uploading=true;updateProviders();try{const files=[...form.elements.attachment.files];if(files.length+attachments.length>4)throw new Error('每条消息最多上传4个附件');for(const file of files){if(file.size>8*1024*1024)throw new Error('单个附件不能超过8MB');const body=new FormData();body.append('file',file);const uploaded=await uploadAPI('/admin/ai/uploads',body);if(disposed)return;attachments.push(uploaded);drawUploads()}}finally{form.elements.attachment.value='';uploading=false;updateProviders()}}));
  messages.addEventListener('click',e=>{
   const button=e.target.closest('[data-ai-reuse-upload]');if(!button||sending||uploading)return;
   const file=detail?.messages.flatMap(m=>m.files||[]).find(f=>f.id===button.dataset.aiReuseUpload&&f.url);
   if(!file)return;
   if(form.elements.mode.value==='image'){showError(new Error('请先切换到对话或文档模式再使用附件'));return}
   if(attachments.some(a=>a.id===file.id)){form.elements.prompt.focus();return}
   if(attachments.length>=4){showError(new Error('每条消息最多使用4个附件'));return}
   attachments.push({...file,linked:true});drawUploads();form.elements.prompt.focus();
  });
  root.querySelector('[data-ai-uploads]').addEventListener('click',e=>{
   const button=e.target.closest('[data-ai-remove-upload]');
   if(!button||sending||uploading)return;
   run(async()=>{
    const file=attachments.find(a=>a.id===button.dataset.aiRemoveUpload);if(!file)return;
    uploading=true;updateProviders();
    try{
     if(!file.linked){
      try{await api('/admin/ai/uploads/'+encodeURIComponent(file.id)+'/discard','POST',{})}
      catch(error){if(error.status!==404)throw error}
     }
     attachments=attachments.filter(a=>a.id!==file.id);drawUploads();
    }finally{uploading=false;updateProviders()}
   },button);
  });
  root.querySelector('[data-ai-plan]').addEventListener('click',e=>{planning=!planning;e.currentTarget.setAttribute('aria-pressed',String(planning));e.currentTarget.classList.toggle('ai-plan-selected',planning);form.elements.prompt.placeholder=planning?'描述目标，先生成计划供你确认…':'输入消息，或上传资料开始分析…';form.elements.prompt.focus()});
  root.querySelector('[data-ai-stop]').addEventListener('click',e=>run(async()=>{const task=workingTask();if(task){await api('/admin/ai/tasks/'+encodeURIComponent(task.id)+'/decision','POST',{decision:'stop'});toast('已请求停止，正在保留已完成的结果');await reload()}},e.currentTarget));
  const historyDialog=root.querySelector('[data-ai-history-dialog]'),rename=root.querySelector('[data-ai-rename]');
  root.addEventListener('click',e=>{const b=e.target.closest('[data-ai-conversation-menu]');if(!b)return;const c=conversations.find(c=>c.id===b.dataset.aiConversationMenu);if(c){rename.elements.id.value=c.id;rename.elements.title.value=c.title;historyDialog.showModal();rename.elements.title.focus()}},{signal:events.signal});
  root.querySelector('[data-ai-history-close]').addEventListener('click',()=>historyDialog.close());
  rename.addEventListener('submit',e=>{e.preventDefault();run(async()=>{const id=rename.elements.id.value,title=rename.elements.title.value;await api('/admin/ai/conversations/'+encodeURIComponent(id)+'/command','POST',{action:'rename',title});const c=conversations.find(c=>c.id===id);if(c)c.title=title;const row=root.querySelector(`[data-ai-conversation-menu="${CSS.escape(id)}"]`).closest('[data-ai-history-title]');row.dataset.aiHistoryTitle=title;row.querySelector('[data-user-content]').textContent=title;historyDialog.close();toast('会话名称已保存')},rename.querySelector('[type=submit]'))});
  root.querySelector('[data-ai-archive]').addEventListener('click',e=>run(async()=>{const id=rename.elements.id.value;await api('/admin/ai/conversations/'+encodeURIComponent(id)+'/command','POST',{action:'archive'});historyDialog.close();toast('会话已归档');if(id===conversationID)navigate('');else{root.querySelector(`[data-ai-conversation-menu="${CSS.escape(id)}"]`).closest('[data-ai-history-title]').remove();conversations=conversations.filter(c=>c.id!==id)}},e.currentTarget));
  const emptyState=()=>{
   const suggestions=chats.length?[
    '检查当前建站进度（品牌、产品、文档、套餐、SEO、GEO）并列出下一步待办',
    '帮我创建并发布一款软件产品，填写详细介绍、核心功能与系统要求',
    '为指定产品批量创建“快速入门”“安装与激活”“常见问题”帮助文档并发布',
    '为软件产品配置月付/年付及永久销售套餐，关联授权策略并发布测试版',
    '一键优化全站及各产品的 SEO 搜索设置与 GEO 设置（llms.txt 摘要 + FAQ）',
    '汇总近 30 天销售、退款与渠道数据，生成可下载的 Excel 经营报表',
   ]:[];
   const guidance=chats.length?'管理员专属全系统 AI 助手：支持建站进度诊断、产品与下载配置、批量文档编写、销售套餐与策略映射、SEO / GEO (llms.txt) 优化及报表生成。也可在任意后台页面按 Ctrl+J 唤出右侧 AI 副驾。':imageService?'输入图片描述，选择尺寸后提交生成任务。':'先<a href="#/admin/ai-models">添加模型服务</a>，即可开始使用。';
   return `<div class="ai-welcome"><span class="ai-welcome-symbol">${aiIcon('hubot')}</span><h2>有什么可以帮你？</h2><p>${guidance}</p><div class="ai-suggestions">${suggestions.map(text=>`<button type="button" data-ai-suggestion="${esc(text)}">${aiIcon('comment-discussion')}<span>${esc(text)}</span>${aiIcon('arrow-right')}</button>`).join('')}</div></div>`;
  };
  reload=async()=>{
   if(disposed||!root.isConnected||loading)return;loading=true;
   try{
    if(conversationID){detail=await api('/admin/ai/conversations/'+encodeURIComponent(conversationID));if(disposed)return;rows=detail.tasks;
     const signature=JSON.stringify(detail);if(signature!==lastSignature){
      const bottom=messages.scrollHeight-messages.scrollTop-messages.clientHeight<100;
      const openTraces=new Set([...messages.querySelectorAll('[data-trace][open]')].map(el=>el.dataset.trace));
      const timeline=aiTimeline(detail);
      messages.innerHTML=timeline.length?timeline.map(({kind,value:m})=>{
       if(kind==='task')return taskCard(m);
       if(kind==='artifact')return artifactCard(m);
       if(m.role==='context')return `<div class="ai-context-note" role="note">${esc(m.content)}</div>`;
       if(m.role==='memory')return `<div class="ai-context-note"><button type="button" class="text-link" data-ai-memory>${esc(m.content)}</button></div>`;
       if(m.role==='tool')return `<details class="ai-tool-trace" data-trace="${esc(m.id)}" ${openTraces.has(m.id)?'open':''}><summary>工具记录 · ${esc(m.content.split('\n')[0])}</summary><pre data-user-content>${esc(m.content)}</pre></details>`;
       return `<article class="ai-message ai-message-${esc(m.role)}"><div class="ai-message-author">${m.role==='user'?'你':m.role==='error'?'任务提示':'Launch AI'}</div><div class="ai-message-text" data-user-content>${m.role==='assistant'?renderPolicyBody(m.content):esc(m.content)}</div><div class="ai-upload-list">${(m.files||[]).map(messageUploadCard).join('')}</div></article>`;
      }).join(''):emptyState();
      if(bottom||!lastSignature)messages.scrollTop=messages.scrollHeight;lastSignature=signature;
     }
     const busy=detail.tasks.some(t=>active(t));root.querySelector('[data-ai-state]').textContent=busy?'正在处理…':'准备就绪';updateProviders();
    }else{messages.innerHTML=emptyState();updateProviders()}
   }finally{loading=false}
  };
  form.addEventListener('submit',event=>{event.preventDefault();if(sending||uploading||!form.reportValidity())return;run(async()=>{
   sending=true;updateProviders();root.querySelector('[data-ai-error]').textContent='';
   try{
    const mode=form.elements.mode.value,content=form.elements.prompt.value.trim();if(!content&&!attachments.length)return;
    if(!conversationID){const c=await api('/admin/ai/conversations','POST',{provider_id:form.elements.service.value});conversationID=c.id;conversations.unshift(c);const nav=root.querySelector('.ai-history nav');if(nav.querySelector('.ai-history-empty'))nav.innerHTML='';nav.insertAdjacentHTML('afterbegin',`<div class="ai-history-row" data-ai-history-title="${esc(c.title)}"><a href="#/admin/ai-assistant/${esc(c.id)}" aria-current="page">${aiIcon('comment-discussion')}<span data-user-content>${esc(c.title)}</span></a><button type="button" class="ai-history-menu" data-ai-conversation-menu="${esc(c.id)}" aria-label="管理会话">•••</button></div>`);history.replaceState(null,'',`#/admin/ai-assistant/${encodeURIComponent(c.id)}`)}
    if(workingTask()){if(attachments.length||mode!=='chat')throw new Error('当前任务只接受文字补充。草稿已保留，可在任务完成后发送。');const payload={content};payload.request_key=submissionKey(payload);await api(`/admin/ai/conversations/${encodeURIComponent(conversationID)}/steer`,'POST',payload)}
    else if(mode==='image'){if(attachments.length)throw new Error('生成图片前请先移除草稿附件');const payload={conversation_id:conversationID,provider_id:form.elements.service.value,model:form.elements.provider.value,capability:mode,filename:form.elements.filename.value||'创作素材',size:form.elements.size.value,prompt:content};payload.request_key=submissionKey(payload);await api('/admin/ai/media','POST',payload)}
    else{const payload={content:(mode==='chat'?'':`请生成可下载的 ${ {excel:'Excel',word:'Word',presentation:'PowerPoint'}[mode]} 文件：\n`)+content,provider_id:form.elements.service.value,model:form.elements.provider.value,files:attachments.map(a=>a.id),planning,auto_approve:scopeInputs.filter(i=>i.checked).map(i=>i.value)};payload.request_key=submissionKey(payload);await api(`/admin/ai/conversations/${encodeURIComponent(conversationID)}/messages`,'POST',payload)}
    scopeInputs.forEach(i=>{i.checked=false});approvalPanel.open=false;pendingSubmission=null;form.elements.prompt.value='';attachments=[];drawUploads();await reload();
   }finally{sending=false;updateProviders()}
  })});
  form.elements.prompt.addEventListener('keydown',event=>{if(event.key==='Enter'&&!event.shiftKey&&!event.isComposing&&event.keyCode!==229){event.preventDefault();if(!form.querySelector('[data-ai-send]').disabled)form.requestSubmit()}});
  await reload();const poll=async()=>{if(disposed||!root.isConnected)return;if(!document.hidden)try{await reload()}catch(e){const state=root.querySelector('[data-ai-state]');if(state)state.textContent='连接中断，正在重试…'}timer=setTimeout(poll,3500)};timer=setTimeout(poll,3500);
 }

 async function models(){
  modelEvents?.abort();modelEvents=new AbortController();
  providers=await api('/admin/ai/providers');if(disposed)return;
  root.innerHTML=heading('AI 模型配置','管理可用的 AI 服务，在聊天中选择服务商和模型。',`<button type="button" data-ai-add>${aiIcon('plus')}添加 AI 服务</button><a class="button secondary" href="#/admin/ai-assistant">打开 AI 助手</a>`)+
   `<div class="ai-provider-filters"><label><span class="sr-only">筛选能力</span><select data-ai-capability><option value="">全部服务</option><option value="chat">聊天与工具调用</option><option value="image">图片生成</option></select></label><label class="ai-search">${aiIcon('search')}<span class="sr-only">搜索配置名称</span><input type="search" placeholder="搜索配置名称或模型" data-ai-provider-search></label></div><section class="ai-provider-grid">${providers.map(p=>`<article class="ai-service-card" data-ai-service-card data-capability="${esc(p.capability)}" data-search="${esc(p.name+' '+p.model)}"><header><span class="ai-avatar">${aiIcon('hubot')}</span><div><h2 data-user-content>${esc(p.name)}</h2><small>${{chat:'聊天与工具调用',image:'图片生成'}[p.capability]}</small></div></header><p class="ai-endpoint" data-user-content>${esc(p.base_url)}</p><p class="ai-key-state">${aiIcon('shield-check')}API Key 已加密保存</p><p class="ai-model-name" data-user-content>${esc(p.model)}</p><small class="ai-model-count">${p.models?.length||1} 个模型</small><div class="ai-service-state"><span>启用状态</span><span class="ai-status ${p.enabled?'ai-status-completed':''}">${p.enabled?'已启用':'已停用'}</span></div><footer><button type="button" class="secondary" data-ai-edit-provider="${esc(p.id)}">${aiIcon('gear')}编辑配置</button>${p.capability==='chat'?`<button type="button" class="secondary" data-ai-refresh-models="${esc(p.id)}">刷新模型</button>`:''}</footer></article>`).join('')}<button type="button" class="ai-service-add" data-ai-add-tile>${aiIcon('plus')}<strong>添加 AI 服务</strong><span>连接聊天或图片模型</span></button></section><dialog class="ai-settings-drawer" data-ai-provider-dialog aria-labelledby="ai-model-editor-title"><header><h2 id="ai-model-editor-title" data-ai-editor-title>连接模型服务</h2><button type="button" class="text-link" data-ai-provider-close>关闭</button></header><form data-ai-provider-form autocomplete="off"><input type="hidden" name="id"><label>服务商预设<select name="preset">${aiPresets.map(p=>`<option value="${p.id}">${esc(p.name)}</option>`).join('')}</select></label><div class="form-row"><label>配置名称<input name="name" maxlength="100" required></label><label>能力<select name="capability"><option value="chat">聊天与工具调用</option><option value="image">图片生成</option></select></label></div><label>API 协议<select name="protocol"><option value="openai">OpenAI 兼容协议</option><option value="anthropic">Anthropic Messages</option><option value="dashscope">百炼图片</option></select></label><label>API 基础地址<input name="base_url" type="url" required maxlength="500" placeholder="https://api.example.com/v1"></label><label>默认模型<input name="model" maxlength="150" placeholder="留空自动读取，或填写服务商的模型标识" spellcheck="false"></label><p class="hint">聊天服务可自动读取模型列表；不提供列表接口的服务请手动填写。</p><label>API Key<input name="api_key" type="password" maxlength="4096" autocomplete="new-password" required></label><label class="check"><input name="enabled" type="checkbox" checked>启用此模型</label>${errorMarkup}<footer class="actions"><button type="submit">保存模型</button><button type="button" class="secondary" data-ai-reset>取消</button></footer></form></dialog>`;
  const form=root.querySelector('[data-ai-provider-form]');
  const preset=()=>{const p=aiPresets.find(x=>x.id===form.elements.preset.value);for(const [key,value] of Object.entries({name:p.name,protocol:p.protocol,capability:p.capability,base_url:p.url}))form.elements[key].value=value;form.elements.model.required=p.capability!=='chat'};preset();
  form.elements.preset.addEventListener('change',preset);form.elements.capability.addEventListener('change',()=>{form.elements.model.required=form.elements.capability.value!=='chat'});
  const reset=()=>{form.reset();form.elements.id.value='';form.elements.api_key.required=true;form.elements.api_key.placeholder='';root.querySelector('[data-ai-editor-title]').textContent='连接模型服务';preset()};
  const drawer=root.querySelector('[data-ai-provider-dialog]'),openNew=()=>{reset();drawer.showModal();form.elements.name.focus()};
  root.querySelector('[data-ai-reset]').addEventListener('click',()=>drawer.close());root.querySelector('[data-ai-provider-close]').addEventListener('click',()=>drawer.close());root.querySelector('[data-ai-add]').addEventListener('click',openNew);root.querySelector('[data-ai-add-tile]').addEventListener('click',openNew);
  let providerSearchTimer=0;
  const filterProviders=()=>{const cap=root.querySelector('[data-ai-capability]').value,q=root.querySelector('[data-ai-provider-search]').value.toLocaleLowerCase();for(const card of root.querySelectorAll('[data-ai-service-card]'))card.hidden=Boolean(cap&&card.dataset.capability!==cap)||!card.dataset.search.toLocaleLowerCase().includes(q)};root.querySelector('[data-ai-capability]').addEventListener('change',filterProviders);root.querySelector('[data-ai-provider-search]').addEventListener('input',()=>{clearTimeout(providerSearchTimer);providerSearchTimer=setTimeout(()=>{if(root.isConnected)filterProviders()},120)});
  root.addEventListener('click',e=>{const refresh=e.target.closest('[data-ai-refresh-models]');if(refresh){run(async()=>{await api('/admin/ai/providers/'+encodeURIComponent(refresh.dataset.aiRefreshModels)+'/refresh','POST',{});toast('模型列表已更新');await models()},refresh);return}const b=e.target.closest('[data-ai-edit-provider]');if(!b)return;const p=providers.find(x=>x.id===b.dataset.aiEditProvider);if(!p)return;for(const key of ['id','name','protocol','capability','base_url','model'])form.elements[key].value=p[key];form.elements.preset.value='custom';form.elements.model.required=p.capability!=='chat';form.elements.enabled.checked=p.enabled;form.elements.api_key.value='';form.elements.api_key.required=false;form.elements.api_key.placeholder='已加密保存；留空保留';root.querySelector('[data-ai-editor-title]').textContent='编辑模型配置';drawer.showModal();form.elements.name.focus()},{signal:modelEvents.signal});
  form.addEventListener('submit',e=>{e.preventDefault();run(async()=>{const payload=Object.fromEntries(new FormData(form));delete payload.preset;payload.enabled=form.elements.enabled.checked;await api('/admin/ai/providers','PUT',payload);toast('模型配置已加密保存');await models()},form.querySelector('[type=submit]'))});
 }

 async function tasks(){
  let filter='',query='',offset=0,total=0;
  root.innerHTML=heading('AI 任务中心','统一核对系统变更、文件生成与媒体创作的执行结果。','<a class="button secondary" href="#/admin/ai-assistant">返回 AI 助手</a>')+`<div class="ai-task-stats" data-ai-task-stats></div><section class="card"><form class="ai-task-toolbar" data-ai-task-search><label>任务状态<select data-ai-filter><option value="">全部状态</option>${Object.entries(statusNames).map(([key,label])=>`<option value="${key}">${label}</option>`).join('')}</select></label><label class="ai-search">${aiIcon('search')}<span class="sr-only">搜索任务</span><input type="search" name="q" maxlength="254" placeholder="搜索任务名称"></label><button type="submit" class="secondary">查询</button><button type="button" class="secondary" data-ai-refresh>刷新</button></form>${errorMarkup}<div data-ai-task-table></div><div class="ai-pagination"><button class="secondary small" data-ai-prev>上一页</button><span data-ai-page></span><button class="secondary small" data-ai-next>下一页</button></div></section>${dialogMarkup()}`;
  reload=async()=>{if(disposed||loading)return;loading=true;try{const page=await api(`/admin/ai/tasks?limit=25&offset=${offset}&status=${encodeURIComponent(filter)}&q=${encodeURIComponent(query)}`);if(disposed)return;rows=page.items;total=page.total;const stats=page.stats||{};root.querySelector('[data-ai-task-stats]').innerHTML=[['待确认',stats.awaiting_confirmation||0],['进行中',(stats.queued||0)+(stats.running||0)+(stats.submitted||0)],['已完成',stats.completed||0],['失败与待核对',(stats.failed||0)+(stats.unknown||0)]].map(([title,count])=>`<article><span>${title}</span><strong>${count}</strong></article>`).join('');
   root.querySelector('[data-ai-task-table]').innerHTML=rows.length?`<div class="table-wrap"><table><thead><tr><th>任务</th><th>类型</th><th>状态</th><th>时间</th><th>操作</th></tr></thead><tbody>${rows.map(t=>`<tr><td><strong data-user-content>${esc(t.title)}</strong>${t.error?`<small class="form-error">${esc(t.error)}</small>`:''}</td><td>${esc(kindNames[t.kind]||t.kind)}</td><td>${status(t)}</td><td>${date(t.created_at)}</td><td><button class="small secondary" data-ai-detail="${esc(t.id)}">${t.status==='awaiting_confirmation'?'审阅任务':'查看详情'}</button> <a href="#/admin/ai-assistant/${esc(t.conversation_id)}">原对话</a></td></tr>`).join('')}</tbody></table></div>`:'<div class="empty"><h2>暂无任务</h2><p>在 AI 助手中提出请求后，任务会显示在这里。</p></div>';
   root.querySelector('[data-ai-page]').textContent=`${total?offset+1:0}–${Math.min(offset+25,total)} / ${total}`;root.querySelector('[data-ai-prev]').disabled=offset===0;root.querySelector('[data-ai-next]').disabled=offset+25>=total;
  }finally{loading=false}};
  root.querySelector('[data-ai-filter]').addEventListener('change',e=>{filter=e.target.value;offset=0;run(reload)});root.querySelector('[data-ai-task-search]').addEventListener('submit',e=>{e.preventDefault();query=e.currentTarget.elements.q.value;offset=0;run(reload)});
  root.querySelector('[data-ai-refresh]').addEventListener('click',e=>run(reload,e.currentTarget));root.querySelector('[data-ai-prev]').addEventListener('click',()=>{offset=Math.max(0,offset-25);run(reload)});root.querySelector('[data-ai-next]').addEventListener('click',()=>{offset+=25;run(reload)});
  await reload();const poll=async()=>{if(disposed||!root.isConnected)return;if(!document.hidden)try{await reload()}catch(e){showError(e)}timer=setTimeout(poll,5000)};timer=setTimeout(poll,5000);
 }

 async function operations(){
  let offset=0,total=0;
  root.innerHTML=heading('AI 操作记录','查看管理员通过 AI 发起的查询、文件生成、变更确认及执行结果。')+`<section class="card"><form class="ai-record-filters" data-ai-record-filters><label>搜索<input name="q" type="search" maxlength="254" placeholder="管理员邮箱、操作或说明"></label><label>操作类型<select name="kind"><option value="">全部操作</option><option value="tools">工具调用</option><option value="tasks">任务与变更</option><option value="settings">模型与定时配置</option></select></label><label>操作结果<select name="status"><option value="">全部结果</option><option value="completed">成功</option><option value="failed">失败</option><option value="awaiting_confirmation">待确认</option><option value="queued">已提交</option><option value="cancelled">已取消</option></select></label><label>开始日期<input type="date" name="from"></label><label>结束日期<input type="date" name="to"></label><button type="submit" class="secondary">查询</button></form>${errorMarkup}<div data-ai-record-table></div><div class="ai-pagination"><button class="small secondary" data-ai-prev>上一页</button><span data-ai-page></span><button class="small secondary" data-ai-next>下一页</button></div></section>`;
  const form=root.querySelector('[data-ai-record-filters]');
  reload=async()=>{if(disposed||loading)return;loading=true;try{const query=new URLSearchParams(new FormData(form));query.set('limit','25');query.set('offset',String(offset));const page=await api('/admin/ai/operations?'+query);if(disposed)return;total=page.total;
   root.querySelector('[data-ai-record-table]').innerHTML=page.items.length?`<div class="table-wrap"><table><thead><tr><th>操作时间</th><th>管理员</th><th>操作</th><th>结果</th><th>说明</th><th>来源</th></tr></thead><tbody>${page.items.map(r=>`<tr><td>${date(r.created_at)}</td><td data-user-content>${esc(r.actor)}</td><td>${esc(r.label)}</td><td>${status(r)}</td><td class="ai-record-summary" data-user-content>${esc(r.summary)}</td><td>${r.conversation_id?`<a href="#/admin/ai-assistant/${esc(r.conversation_id)}">原对话</a>`:'—'}</td></tr>`).join('')}</tbody></table></div>`:'<div class="empty"><h2>暂无 AI 操作记录</h2><p>使用 AI 后，查询、配置与任务执行记录会自动保留。</p></div>';
   root.querySelector('[data-ai-page]').textContent=`${total?offset+1:0}–${Math.min(offset+25,total)} / ${total}`;root.querySelector('[data-ai-prev]').disabled=offset===0;root.querySelector('[data-ai-next]').disabled=offset+25>=total;
  }finally{loading=false}};
  form.addEventListener('submit',e=>{e.preventDefault();offset=0;run(reload,form.querySelector('button'))});root.querySelector('[data-ai-prev]').addEventListener('click',()=>{offset=Math.max(0,offset-25);run(reload)});root.querySelector('[data-ai-next]').addEventListener('click',()=>{offset+=25;run(reload)});await reload();
 }

 async function mcp(){
  modelEvents?.abort();modelEvents=new AbortController();
  const data=await api('/admin/ai/mcp-connections');if(disposed)return;
  const isActive=c=>!c.revoked_at&&(c.expires_at===null||new Date(c.expires_at)>new Date());
  root.innerHTML=heading('MCP 接入','让外部 AI 客户端按管理员授权查询和管理当前系统。',`<button type="button" data-ai-mcp-create>${aiIcon('plus')}新增连接</button>`)+`<div class="ai-mcp-overview"><section class="card"><h2>${aiIcon('plug')}MCP 服务地址</h2><div class="ai-mcp-endpoint"><code data-user-content>${esc(data.endpoint)}</code><button type="button" class="secondary small" data-ai-mcp-copy-endpoint>复制地址</button></div><p class="hint">使用 Streamable HTTP，与系统共用服务端口。</p></section><section class="card"><h2>连接外部 AI 客户端</h2><p class="hint">创建连接后，将服务地址和 Bearer 令牌添加到客户端。变更任务统一回到后台确认，执行结果可在任务中心查看。</p><a href="#/admin/ai-tasks">打开 AI 任务中心 →</a></section></div><section class="card"><div class="ai-task-toolbar"><h2>我的连接</h2><label><span class="sr-only">连接状态</span><select data-ai-mcp-filter><option value="active">有效连接</option><option value="all">全部连接</option></select></label><label class="ai-search">${aiIcon('search')}<span class="sr-only">搜索连接名称</span><input type="search" placeholder="搜索连接名称" data-ai-mcp-search></label></div>${errorMarkup}<div class="table-wrap"><table><thead><tr><th>连接名称</th><th>授权范围</th><th>有效期</th><th>状态</th><th>操作</th></tr></thead><tbody>${data.items.map(c=>`<tr data-ai-mcp-row data-active="${isActive(c)}" data-name="${esc(c.name)}"><td><strong data-user-content>${esc(c.name)}</strong></td><td>${c.allow_proposals?'查询系统、提出变更':'查询系统'}</td><td>${c.expires_at===null?'永久':date(c.expires_at)}</td><td><span class="ai-status ${isActive(c)?'ai-status-completed':'ai-status-cancelled'}">${c.revoked_at?'已撤销':isActive(c)?'有效':'已过期'}</span></td><td><a href="#/admin/ai-assistant/${esc(c.conversation_id)}">原对话</a>${isActive(c)?` <button type="button" class="small text-link" data-ai-mcp-revoke="${esc(c.id)}">撤销</button>`:''}</td></tr>`).join('')}</tbody></table></div><div class="empty" data-ai-mcp-empty hidden><h2>暂无连接</h2><p>创建连接后，外部 AI 即可按授权使用系统工具。</p></div></section><dialog class="ai-settings-drawer" data-ai-mcp-dialog aria-labelledby="ai-mcp-title"><header><h2 id="ai-mcp-title">新增 MCP 连接</h2><button type="button" class="text-link" data-ai-mcp-close>关闭</button></header><form data-ai-mcp-form><label>连接名称<input name="name" required maxlength="100" placeholder="例如：办公电脑的 AI 客户端"></label><label>有效期<select name="expiry"><option value="days">按天到期</option><option value="permanent">永久</option></select></label><label data-mcp-days>有效天数<input name="days" type="number" min="1" max="365" step="1" value="30" required></label><label>授权范围<select name="scope"><option value="read">查询系统数据</option><option value="propose">查询系统数据，并可提出变更</option></select></label><p class="hint">变更仍需你在 Launch 后台逐项确认。令牌仅在创建时显示一次。</p><p class="form-error" data-ai-mcp-error role="alert"></p><button type="submit">创建连接</button></form><section class="ai-mcp-created" data-ai-mcp-result hidden></section></dialog>`;
  const dialog=root.querySelector('[data-ai-mcp-dialog]'),form=root.querySelector('[data-ai-mcp-form]');let newToken='',newConfig='';
  const copy=async value=>{await navigator.clipboard.writeText(value);toast('已复制')};
  form.elements.expiry.addEventListener('change',()=>{
   const permanent=form.elements.expiry.value==='permanent';
   form.elements.days.disabled=permanent;
   form.querySelector('[data-mcp-days]').hidden=permanent;
  });
  const filter=()=>{const value=root.querySelector('[data-ai-mcp-filter]').value,q=root.querySelector('[data-ai-mcp-search]').value.toLocaleLowerCase();let shown=0;for(const row of root.querySelectorAll('[data-ai-mcp-row]')){row.hidden=(value==='active'&&row.dataset.active!=='true')||!row.dataset.name.toLocaleLowerCase().includes(q);if(!row.hidden)shown++}root.querySelector('[data-ai-mcp-empty]').hidden=shown>0};filter();
  root.querySelector('[data-ai-mcp-filter]').addEventListener('change',filter);root.querySelector('[data-ai-mcp-search]').addEventListener('input',filter);
  root.querySelector('[data-ai-mcp-create]').addEventListener('click',()=>{dialog.showModal();form.elements.name.focus()});root.querySelector('[data-ai-mcp-copy-endpoint]').addEventListener('click',e=>run(()=>copy(data.endpoint),e.currentTarget));
  const close=()=>{dialog.close();newToken='';newConfig='';root.querySelector('[data-ai-mcp-result]').replaceChildren();if(form.hidden)run(mcp)};root.querySelector('[data-ai-mcp-close]').addEventListener('click',close);dialog.addEventListener('cancel',e=>{e.preventDefault();close()});
  form.addEventListener('submit',e=>{e.preventDefault();run(async()=>{const error=root.querySelector('[data-ai-mcp-error]');error.textContent='';try{const created=await api('/admin/ai/mcp-connections','POST',{name:form.elements.name.value,days:form.elements.expiry.value==='permanent'?0:form.elements.days.valueAsNumber,allow_proposals:form.elements.scope.value==='propose'});if(disposed)return;newToken=created.token;let activePreset='claude-code';newConfig=mcpClientConfig(activePreset,created.endpoint,newToken);form.hidden=true;const result=root.querySelector('[data-ai-mcp-result]');result.hidden=false;result.innerHTML=`<h3>连接已创建</h3><p class="hint">请保存令牌，关闭后无法再次查看。</p><label>连接令牌<textarea data-ai-token dir="ltr" rows="2" readonly spellcheck="false" translate="no" autocomplete="off"></textarea></label><div class="actions"><button type="button" data-ai-copy-token>复制令牌</button><button type="button" class="secondary" data-ai-copy-config>复制含令牌配置</button></div><h3>配置到客户端</h3><label>客户端格式<select data-ai-mcp-preset><option value="claude-code">Claude Code (.mcp.json)</option><option value="cursor">Cursor (mcp.json)</option><option value="codex">Codex (config.toml)</option><option value="http">通用 Streamable HTTP</option></select></label><pre data-ai-mcp-snippet data-user-content>${esc(mcpClientConfig(activePreset,created.endpoint))}</pre><a href="#/admin/ai-assistant/${esc(created.connection.conversation_id)}">查看此连接的对话记录</a>`;const tokenField=result.querySelector('[data-ai-token]');tokenField.value=newToken;
     result.querySelector('[data-ai-mcp-preset]').addEventListener('change',ev=>{activePreset=ev.target.value;newConfig=mcpClientConfig(activePreset,created.endpoint,newToken);result.querySelector('[data-ai-mcp-snippet]').textContent=mcpClientConfig(activePreset,created.endpoint);});
     result.querySelector('[data-ai-copy-token]').addEventListener('click',e=>run(async()=>{
      try{await copy(tokenField.value)}catch{tokenField.focus();tokenField.select();toast('请手动复制已选中的令牌')}
     },e.currentTarget));result.querySelector('[data-ai-copy-config]').addEventListener('click',e=>run(()=>copy(newConfig),e.currentTarget))}catch(err){error.textContent=err.message}},form.querySelector('[type=submit]'))});
  root.addEventListener('click',e=>{const b=e.target.closest('[data-ai-mcp-revoke]');if(!b)return;const c=data.items.find(c=>c.id===b.dataset.aiMcpRevoke);dialog.querySelector('header h2').textContent='撤销 MCP 连接';form.hidden=true;const result=root.querySelector('[data-ai-mcp-result]');result.hidden=false;result.innerHTML=`<p>撤销 <strong data-user-content>${esc(c.name)}</strong> 后，该客户端的令牌立即失效，尚未执行的变更会取消。</p><button type="button" data-ai-revoke-confirm>确认撤销</button>`;result.querySelector('[data-ai-revoke-confirm]').addEventListener('click',e=>run(async()=>{await api('/admin/ai/mcp-connections/'+encodeURIComponent(c.id)+'/revoke','POST',{});dialog.close();toast('连接已撤销');await mcp()},e.currentTarget));dialog.showModal()},{signal:modelEvents.signal});
 }

 async function schedules(){
  scheduleEvents?.abort();scheduleEvents=new AbortController();
  let scheduleRows;[providers,conversations,scheduleRows]=await Promise.all([api('/admin/ai/providers'),api('/admin/ai/conversations'),api('/admin/ai/schedules')]);if(disposed)return;
  const chatProviders=providers.filter(p=>p.enabled&&p.capability==='chat');
  const frequencyName=s=>{const spec=s.spec||{};return {daily:'每天 '+spec.at,weekly:'每周 '+(spec.weekdays||[]).map(d=>'日一二三四五六'[d]).join('、')+' '+spec.at,monthly:'每月 '+spec.month_day+' 日 '+spec.at,once:'单次执行'}[spec.frequency]||'每 '+s.interval_minutes+' 分钟'};
  root.innerHTML=heading('AI 定时任务','定时查询数据、分析异常，报告发送到指定对话。',`<button type="button" data-ai-new-schedule>${aiIcon('plus')}新增定时任务</button>`)+`<section class="card">${errorMarkup}<div class="table-wrap"><table><thead><tr><th>任务名称</th><th>执行时间</th><th>状态</th><th>下次执行</th><th>操作</th></tr></thead><tbody>${scheduleRows.map(s=>`<tr><td><strong data-user-content>${esc(s.name)}</strong><small class="ai-schedule-goal" data-user-content>${esc(s.goal)}</small></td><td>${esc(frequencyName(s))}<small>${esc(s.spec?.time_zone||'')}</small></td><td><span class="ai-status ${s.enabled?'ai-status-completed':'ai-status-cancelled'}">${s.enabled?'已启用':'已暂停'}</span></td><td>${s.enabled?date(s.next_run_at):'—'}</td><td><button type="button" class="small secondary" data-ai-edit-schedule="${esc(s.id)}">编辑</button> <a href="#/admin/ai-assistant/${esc(s.conversation_id)}">查看报告</a></td></tr>`).join('')}</tbody></table></div>${scheduleRows.length?'':'<div class="empty"><h2>暂无定时任务</h2><p>创建一个检查计划，让 AI 按时汇总经营数据。</p></div>'}</section><dialog class="ai-settings-drawer" data-ai-schedule-dialog aria-labelledby="ai-schedule-title"><header><h2 id="ai-schedule-title">设置定时任务</h2><button type="button" class="text-link" data-ai-schedule-close>关闭</button></header><form data-ai-schedule-form>${!conversations.length||!chatProviders.length?'<p class="hint">请先<a href="#/admin/ai-models">配置聊天模型</a>，再到<a href="#/admin/ai-assistant">AI 助手</a>创建接收报告的对话。</p>':''}<input name="id" type="hidden"><label>名称<input name="name" required maxlength="100"></label><label>要检查和分析什么<textarea name="goal" required rows="4" maxlength="8000" placeholder="检查待处理订单和授权同步异常，给出处理建议"></textarea></label><label>结果发送到<select name="conversation_id" required>${selectOptions(conversations,'',c=>c.title)}</select></label><label>AI 服务<select name="provider_id" required>${selectOptions(chatProviders,'',p=>p.name)}</select></label><label>模型<select name="model" required></select></label><label>执行频率<select name="frequency"><option value="daily">每天</option><option value="weekly">每周</option><option value="monthly">每月</option><option value="interval">固定间隔</option><option value="once">指定时间执行一次</option></select></label><label data-ai-schedule-interval>执行间隔（分钟）<input name="interval_minutes" type="number" value="1440" min="15" max="43200"></label><label data-ai-schedule-zone>时区<select name="time_zone"><option value="Asia/Shanghai">中国标准时间</option><option value="UTC">UTC</option><option value="America/New_York">纽约时间</option><option value="Europe/Berlin">柏林时间</option><option value="Asia/Tokyo">东京时间</option></select></label><label data-ai-schedule-at>执行时间<input name="at" type="time" value="09:00"></label><fieldset class="ai-weekdays" data-ai-schedule-weekdays><legend>每周执行日</legend>${['日','一','二','三','四','五','六'].map((label,d)=>`<label><input type="checkbox" name="weekday" value="${d}" ${d===1?'checked':''}>${label}</label>`).join('')}</fieldset><label data-ai-schedule-month>每月几号<input name="month_day" type="number" min="1" max="31" value="1"><small>没有该日期的月份会跳过。</small></label><label data-ai-schedule-once>执行时间（本机时区）<input name="once_at" type="datetime-local"></label><label class="check"><input name="enabled" type="checkbox" checked>启用定时检查</label><p class="hint">定时任务查询和分析数据，结果回到对话。系统修改、文件和媒体生成由你另行发起。</p><p class="form-error" data-ai-schedule-error role="alert"></p><footer class="actions"><button type="submit" ${conversations.length&&chatProviders.length?'':'disabled'}>保存任务</button><button type="button" class="secondary" data-ai-schedule-cancel>取消</button></footer></form></dialog>`;
  const form=root.querySelector('[data-ai-schedule-form]'),drawer=root.querySelector('[data-ai-schedule-dialog]');
  const models=(value='')=>{const p=chatProviders.find(p=>p.id===form.elements.provider_id.value);form.elements.model.innerHTML=selectOptions(p?.models?.length?p.models:[{id:p?.model||'',name:p?.model||'请选择 AI 服务'}],value||p?.model,m=>m.name||m.id)};models();form.elements.provider_id.addEventListener('change',()=>models());
  const frequency=()=>{const f=form.elements.frequency.value;for(const [key,show] of Object.entries({interval:f==='interval',zone:!['once','interval'].includes(f),at:!['once','interval'].includes(f),weekdays:f==='weekly',month:f==='monthly',once:f==='once'}))root.querySelector('[data-ai-schedule-'+key+']').hidden=!show;form.elements.interval_minutes.required=f==='interval';form.elements.at.required=!['once','interval'].includes(f);form.elements.once_at.required=f==='once'};frequency();form.elements.frequency.addEventListener('change',frequency);
  const close=()=>drawer.close();root.querySelector('[data-ai-schedule-close]').addEventListener('click',close);root.querySelector('[data-ai-schedule-cancel]').addEventListener('click',close);
  root.querySelector('[data-ai-new-schedule]').addEventListener('click',()=>{form.reset();form.elements.id.value='';models();frequency();drawer.showModal();form.elements.name.focus()});
  root.addEventListener('click',e=>{const b=e.target.closest('[data-ai-edit-schedule]');if(!b)return;const s=scheduleRows.find(x=>x.id===b.dataset.aiEditSchedule);if(!s)return;for(const key of ['id','name','goal','conversation_id','provider_id','interval_minutes'])form.elements[key].value=s[key];models(s.model);form.elements.enabled.checked=s.enabled;const spec=s.spec||{};form.elements.frequency.value=spec.frequency||'interval';form.elements.time_zone.value=spec.time_zone||'Asia/Shanghai';form.elements.at.value=spec.at||'09:00';form.elements.month_day.value=spec.month_day||1;for(const box of form.querySelectorAll('[name=weekday]'))box.checked=(spec.weekdays||[1]).includes(Number(box.value));form.elements.once_at.value=spec.once_at?new Date(new Date(spec.once_at).getTime()-new Date(spec.once_at).getTimezoneOffset()*60000).toISOString().slice(0,16):'';frequency();drawer.showModal();form.elements.name.focus()},{signal:scheduleEvents.signal});
  form.addEventListener('submit',e=>{e.preventDefault();run(async()=>{const payload={};for(const key of ['id','name','goal','conversation_id','provider_id','model'])payload[key]=form.elements[key].value;payload.interval_minutes=Number(form.elements.interval_minutes.value)||1440;payload.enabled=form.elements.enabled.checked;const f=form.elements.frequency.value;payload.spec={frequency:f};if(!['interval','once'].includes(f)){payload.spec.time_zone=form.elements.time_zone.value;payload.spec.at=form.elements.at.value}if(f==='weekly')payload.spec.weekdays=[...form.querySelectorAll('[name=weekday]:checked')].map(b=>Number(b.value));if(f==='monthly')payload.spec.month_day=Number(form.elements.month_day.value);if(f==='once')payload.spec.once_at=new Date(form.elements.once_at.value).toISOString();try{await api('/admin/ai/schedules','PUT',payload);drawer.close();toast('定时任务已保存');await schedules()}catch(err){root.querySelector('[data-ai-schedule-error]').textContent=err.message}},form.querySelector('[type=submit]'))});
 }
}
