import test from 'node:test';
import assert from 'node:assert/strict';
import {artifactCard,aiPresets,aiTimeline,groupAIProviders,uploadCard,messageUploadCard} from '../internal/httpapi/web/ai-workspace.js';

test('receipts anchor approvals and files to their own tool call across later messages',()=>{
 const msg=(id,role,content)=>({id,role,content,task_id:'parent',created_at:'2026-12-14'});
 const messages=[msg('request','user','开始'),msg('proposal','tool','propose_change\n{"task_id":"child"}'),msg('file','tool','generate_excel\n{"task_id":"parent","id":"doc"}'),msg('query','tool','query_system\n{"id":"child"}'),msg('next','user','继续')];
 for(const status of ['awaiting_confirmation','completed']){
  const tasks=[{id:'child',kind:'operation',status,parent_task_id:'parent'},{id:'parent',kind:'chat',status:'running'}];
  const timeline=aiTimeline({messages,tasks,artifacts:[{id:'doc',task_id:'parent'}]});
  assert.deepEqual(timeline.map(e=>e.value.id),['request','parent','proposal','child','file','doc','query','next']);
 }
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
