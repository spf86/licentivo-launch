const esc=value=>String(value??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const date=value=>new Date(value).toLocaleDateString();
const button=(action,label,style='text-link')=>`<button type="button" class="${style}" data-memory-action="${action}">${label}</button>`;

export function memoryCards(items,search=''){
 const query=search.trim().toLowerCase();
 const matches=items.filter(m=>[m.topic,m.value,m.pending].some(v=>v?.toLowerCase().includes(query)))
  .sort((a,b)=>Number(Boolean(b.pending))-Number(Boolean(a.pending))||Date.parse(b.updated_at)-Date.parse(a.updated_at));
 if(!matches.length)return `<p class="ai-memory-empty">${query?'没有匹配的记忆':'还没有长期记忆'}</p>`;
 return matches.map(m=>`<article data-memory-id="${esc(m.id)}" class="ai-memory-item">
  <header><strong data-user-content>${esc(m.topic)}</strong>${m.pending?'<span class="ai-memory-warning">待解决</span>':''}</header>
  ${m.pending?'<small>原内容</small>':''}<p data-user-content>${esc(m.value)}</p>
  ${m.pending?`<div class="ai-memory-review"><small>新内容</small><p data-user-content>${esc(m.pending)}</p><small>确认前暂停引用这条记忆</small>
    <div class="actions">${button('keep','保留原内容','secondary small')}${button('accept','采用新内容','small')}</div></div>`:''}
  <footer><div class="ai-memory-meta"><span>${m.source==='auto'?'自动提取':'手动保存'}</span><span>${m.global?'所有对话':'相关对话'}</span>
   ${m.expires_at?`<span><span>到期</span> ${date(m.expires_at)}</span>`:'<span>长期保留</span>'}</div>
   <div class="actions">${button('edit','编辑')}${button('forget','遗忘','text-link ai-memory-danger')}</div></footer></article>`).join('');
}

function editor(m){
 return `<form data-memory-editor>
  <label>主题<input name="topic" maxlength="48" value="${esc(m?.topic)}" placeholder="例如，报表格式" required></label>
  <label>记忆内容<textarea name="value" rows="3" maxlength="240" required>${esc(m?.value)}</textarea></label>
  <label>保留期限<select name="days">${m?.expires_at?'<option value="">保持原到期日</option>':''}<option value="0">长期保留</option><option value="30">30 天</option><option value="90">90 天</option><option value="180">180 天</option><option value="365">365 天</option></select></label>
  <label class="ai-memory-check"><input type="checkbox" name="global" ${m?.global?'checked':''}>所有对话都可引用</label>
  <div class="actions">${button('back','取消','secondary')}<button type="submit">保存</button></div></form>`;
}

export function bindMemoryManager(root,api,signal){
 const dialog=document.createElement('dialog');
 dialog.className='ai-memory-dialog';
 dialog.setAttribute('aria-labelledby','ai-memory-title');
 root.append(dialog);
 const endpoint='/admin/ai/memories';
 let book=null,query='',editing=null,busy=false,generation=0;
 const find=selector=>dialog.querySelector(selector);
 function draw(title,html){
  dialog.innerHTML=`<header><h2 id="ai-memory-title">${title}</h2>${button('close','关闭')}</header>
   <p class="form-error" role="alert" data-memory-error hidden></p>${html}`;
  dialog.scrollTop=0;
 }
 function main(){
  editing=null;
  draw('长期记忆',`<div class="ai-memory-controls">
    <label class="ai-memory-check"><input name="enabled" type="checkbox" ${book.enabled?'checked':''}>跨会话使用记忆</label>
    <label class="ai-memory-check"><input name="automatic" type="checkbox" ${book.automatic?'checked':''} ${book.enabled?'':'disabled'}>自动提取记忆</label>
   </div>
   <p class="hint">仅当前账号可见。自动提取会调用当前模型，默认保留 180 天。关闭跨会话记忆会同时暂停提取。</p>
   <div class="ai-memory-tools"><input type="search" name="query" value="${esc(query)}" placeholder="搜索记忆" aria-label="搜索记忆">${button('add','添加记忆','small')}</div>
   <div data-memory-list>${memoryCards(book.items,query)}</div>
   <footer><span class="hint">${book.items.length} / 100</span>${book.items.length?button('clear','清空全部记忆','text-link ai-memory-danger'):''}</footer>`);
 }
 async function request(payload){
  if(busy)return;
  const ticket=++generation;
  busy=true;
  dialog.setAttribute('aria-busy','true');
  try{
   const result=payload?await api(endpoint,'POST',{...payload,revision:book.revision}):await api(endpoint);
   if(ticket!==generation||signal.aborted)return;
   book=result;
   if(['save','clear'].includes(payload?.action))query='';
   main();
  }catch(error){
   if(ticket!==generation||signal.aborted)return;
   const message=find('[data-memory-error]');
   message.hidden=false;
   message.textContent=error.message;
   message.insertAdjacentHTML('beforeend',button('refresh','刷新','secondary small'));
   for(const name of ['enabled','automatic']){
    const input=find('[name="'+name+'"]');
    if(input)input.checked=book[name];
   }
   dialog.scrollTop=0;
  }finally{
   if(ticket===generation){busy=false;dialog.removeAttribute('aria-busy')}
  }
 }
 root.addEventListener('click',event=>{
  if(!event.target.closest('[data-ai-memory]')||dialog.open)return;
  query='';draw('长期记忆','<p class="hint">加载中…</p>');
  dialog.showModal();
  request();
 },{signal});
 dialog.addEventListener('close',()=>{
  generation++;busy=false;book=null;editing=null;dialog.replaceChildren();
 });
 dialog.addEventListener('input',event=>{
  if(event.target.name!=='query')return;
  query=event.target.value;
  find('[data-memory-list]').innerHTML=memoryCards(book.items,query);
 });
 dialog.addEventListener('change',event=>{
  if(!['enabled','automatic'].includes(event.target.name))return;
  request({action:'settings',enabled:find('[name=enabled]').checked,automatic:find('[name=automatic]').checked});
 });
 dialog.addEventListener('click',event=>{
  const target=event.target.closest('[data-memory-action]');
  if(!target)return;
  const action=target.dataset.memoryAction;
  if(action==='close'){dialog.close();return}
  if(busy)return;
  if(action==='refresh'){request();return}
  if(action==='back'){main();return}
  const id=target.closest('[data-memory-id]')?.dataset.memoryId;
  const m=book.items.find(item=>item.id===id);
  if(action==='edit'||action==='add'){
   editing=m;
   draw(m?'编辑记忆':'添加记忆',editor(m));
   find('[name=topic]').focus();
  }else if(action==='accept'||action==='keep'){
   request({action,id});
  }else if(action==='forget'||action==='clear'){
   draw(m?'遗忘这条记忆？':'清空全部记忆？',`<div data-memory-id="${esc(id)}">
    ${m?`<strong data-user-content>${esc(m.topic)}</strong>`:''}
    <p>遗忘后将停止跨会话引用，原对话和已有备份仍会保留。此操作无法撤销。</p>
    <div class="actions">${button('back','取消','secondary')}${button(m?'confirm-forget':'confirm-clear',m?'确认遗忘':'确认清空','ai-memory-confirm')}</div></div>`);
   find('[data-memory-action=back]').focus();
  }else if(action==='confirm-forget'||action==='confirm-clear'){
   request(action==='confirm-clear'?{action:'clear'}:{action:'forget',id});
  }
 });
 dialog.addEventListener('submit',event=>{
  event.preventDefault();
  const form=event.target.elements;
  const payload={action:'save',id:editing?.id,topic:form.topic.value.trim(),value:form.value.value.trim(),global:form.global.checked};
  if(form.days.value!=='')payload.days=Number(form.days.value);
  request(payload);
 });
}
