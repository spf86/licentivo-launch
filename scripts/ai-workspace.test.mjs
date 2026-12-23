import test from 'node:test';
import assert from 'node:assert/strict';
import {memoryCards} from '../internal/httpapi/web/ai-memory.js';
import {aiApprovalScopes,artifactCard,aiPresets,aiTimeline,groupAIProviders,mcpClientConfig,uploadCard,messageUploadCard} from '../internal/httpapi/web/ai-workspace.js';
import {canUseAdminAI,copilotPageContext} from '../internal/httpapi/web/ai-copilot.js';
import {workspaceAccountMenu} from '../internal/httpapi/web/workspace.js';

test('receipts anchor approvals and files to their own tool call across later messages',()=>{
 const msg=(id,role,content)=>({id,role,content,task_id:'parent',created_at:'2026-12-14'});
 const messages=[msg('request','user','开始'),msg('proposal','tool','propose_change\n{"task_id":"child"}'),msg('file','tool','generate_excel\n{"task_id":"parent","id":"doc"}'),msg('query','tool','query_system\n{"id":"child"}'),msg('next','user','继续')];
 for(const status of ['awaiting_confirmation','completed']){
  const tasks=[{id:'child',kind:'operation',status,parent_task_id:'parent'},{id:'parent',kind:'chat',status:'running'}];
  const timeline=aiTimeline({messages,tasks,artifacts:[{id:'doc',task_id:'parent'}]});
  assert.deepEqual(timeline.map(e=>e.value.id),['request','parent','proposal','child','file','doc','query','next']);
 }
});

test('compaction notices stay between the original request and reply without displacing receipts',()=>{
 const messages=[
  {id:'ask',task_id:'chat',role:'user',content:'继续'},
  {id:'tool',task_id:'chat',role:'tool',content:'propose_change\n{"task_id":"review"}'},
  {id:'compressed',task_id:'chat',role:'context',content:'已自动压缩上下文'},
  {id:'reply',task_id:'chat',role:'assistant',content:'已处理'},
 ];
 const tasks=[{id:'chat',kind:'chat',status:'completed'},{id:'review',kind:'operation',status:'completed',parent_task_id:'chat'}];
 assert.deepEqual(aiTimeline({messages,tasks}).map(e=>e.value.id),['ask','tool','review','compressed','reply']);
});

test('memory cards escape content, surface conflicts first and search pending values',()=>{
 const items=[{id:'1',topic:'报表格式',value:'Excel'},{id:'2',topic:'<script>',value:'<img onerror=bad>',pending:'Orchid & Co'}];
 const cards=memoryCards(items);
 assert.ok(cards.indexOf('data-memory-id="2"')<cards.indexOf('data-memory-id="1"'));
 assert.ok(cards.includes('data-memory-action="accept"')&&cards.includes('data-memory-action="keep"'));
 assert.ok(!cards.includes('<script>')&&!cards.includes('<img')&&cards.includes('Orchid &amp; Co'));
 assert.ok(!memoryCards(items,'orchid').includes('Excel'));
 assert.ok(memoryCards([]).includes('还没有长期记忆'));
});

test('generated media can only link to authenticated first-party artifact routes',()=>{
 const base={filename:'<script>report.xlsx',size:100,mime:'image/png'};
 for(const url of ['javascript:alert(1)','https://evil.invalid/image','/api/v1/product-document-images/123'])assert.equal(artifactCard({...base,url}),'');
 const card=artifactCard({...base,url:'/api/v1/admin/ai/artifacts/12345678-1234-1234-1234-123456789abc'});
 assert.ok(card.includes('&lt;script&gt;report.xlsx'));assert.ok(!card.includes('<script>'));assert.ok(card.includes('?preview=1'));
});

test('chat and media providers are configured separately',()=>{
 assert.equal(new Set(aiPresets.map(p=>p.id)).size,aiPresets.length);
 assert.ok(aiPresets.some(p=>p.id==='deepseek'&&p.capability==='chat'));
 assert.ok(aiPresets.some(p=>p.protocol==='anthropic'));
 assert.ok(aiPresets.some(p=>p.id==='wan-image'&&p.protocol==='dashscope'&&p.capability==='image'));
 assert.deepEqual([...new Set(aiPresets.map(p=>p.capability))].sort(),['chat','image']);
});

test('service accounts and discovered models retain their own selection identities',()=>{
 const common={enabled:true,capability:'chat',protocol:'openai',base_url:'https://api.example.com/v1',model:'default'};
 const groups=groupAIProviders([{...common,id:'one',name:'Office account',models:[{id:'chat',name:'Chat'},{id:'vision',name:'Vision'}]},{...common,id:'two',name:'Other account'},{...common,id:'disabled',enabled:false}], 'chat');
 assert.equal(groups.length,2);assert.equal(groups[0].id,'one');assert.equal(groups[0].models[1].id,'vision');assert.equal(groups[1].models[0].id,'default');
});

test('upload links escape labels and reject external destinations',()=>{
 const upload={filename:'<img onerror=bad>.csv',size:10,url:'/api/v1/admin/ai/uploads/12345678-1234-1234-1234-123456789abc'};
 assert.ok(uploadCard(upload).includes('&lt;img onerror=bad&gt;.csv'));assert.equal(uploadCard({...upload,url:'https://elsewhere.invalid/file'}),'');
});

test('conversation attachments expose reuse only for a matching available file',()=>{
 const id='12345678-1234-1234-1234-123456789abc', file={id,filename:'a&b.csv',size:22,url:'/api/v1/admin/ai/uploads/'+id};
 assert.ok(messageUploadCard(file).includes('data-ai-reuse-upload="'+id+'"'));
 assert.ok(messageUploadCard({...file,url:''}).includes('已过期'));
 assert.ok(!messageUploadCard({...file,url:''}).includes('<button'));
 assert.equal(messageUploadCard({...file,id:'wrong'}),'');
 assert.equal(messageUploadCard({...file,url:'https://elsewhere.invalid'}),'');
});

test('AI UI and Copilot strictly exclude customers, non-admin staff, and storefront routes',()=>{
 const admin={role:'admin',email:'owner@example.test',password_change_required:false};
 assert.equal(canUseAdminAI(admin,['admin','overview']),true);
 assert.equal(canUseAdminAI(admin,['admin','settings','geo']),true);

 // Never allow regular customers, anonymous visitors, non-admin staff, uninitialized admins, or storefront/account routes.
 assert.equal(canUseAdminAI(null,['admin','overview']),false);
 assert.equal(canUseAdminAI({role:'customer',email:'buyer@example.test'},['admin','overview']),false);
 assert.equal(canUseAdminAI({role:'customer',email:'buyer@example.test'},['account']),false);
 assert.equal(canUseAdminAI({role:'operations',email:'ops@example.test'},['admin','product']),false);
 assert.equal(canUseAdminAI({role:'support',email:'sup@example.test'},['admin','users']),false);
 assert.equal(canUseAdminAI({...admin,password_change_required:true},['admin','overview']),false);
 assert.equal(canUseAdminAI(admin,['home']),false);
 assert.equal(canUseAdminAI(admin,['account']),false);
 assert.equal(canUseAdminAI(admin,['product','my-app']),false);

 assert.ok(workspaceAccountMenu(admin).includes('id="console-copilot-toggle"'));
 assert.ok(!workspaceAccountMenu({role:'customer',email:'buyer@example.test'}).includes('copilot'));
 assert.ok(!workspaceAccountMenu({role:'operations',email:'ops@example.test'}).includes('copilot'));
 assert.ok(!workspaceAccountMenu({role:'support',email:'sup@example.test'}).includes('copilot'));
 assert.ok(!workspaceAccountMenu({...admin,password_change_required:true}).includes('copilot'));
});

test('Copilot page context and MCP client presets cover post-install setup workflows',()=>{
 const geoCtx=copilotPageContext(['admin','product','geo','prod-42'],'zh-CN');
 assert.equal(geoCtx.product_id,'prod-42');
 assert.equal(geoCtx.page_title,'产品 GEO 设置');
 assert.ok(geoCtx.suggestions.some(s=>s.includes('llms.txt')||s.includes('GEO')));

 const docCtx=copilotPageContext(['admin','documents'],'en');
 assert.equal(docCtx.page_title,'文档管理');
 assert.equal(docCtx.locale,'en');
 const editor={querySelector:sel=>sel==='[data-doc-context]'?{dataset:{productId:'selected-product',contentLocale:'fr'}}:{value:'ja'}};
 const selected=copilotPageContext(['admin','documents'],'en',editor);
 assert.equal(selected.product_id,'selected-product');
 assert.equal(selected.locale,'fr');
 assert.equal(copilotPageContext(['admin','product','geo','prod-42'],'en',editor).locale,'ja');
 assert.match(aiApprovalScopes.find(s=>s.id==='catalog_setup').description,/条款保存与发布/);

 assert.equal(aiApprovalScopes.length,6);
 assert.ok(mcpClientConfig('claude-code','https://store.example/mcp','tok_123').includes('"type": "http"'));
 assert.ok(mcpClientConfig('codex','https://store.example/mcp','tok_123').includes('[mcp_servers.licentivo_launch]'));
});
