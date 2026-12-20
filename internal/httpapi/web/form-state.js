// Overrides describe the values acknowledged by a save response. The current
// form can already contain newer edits and must keep a different fingerprint.
export function formFingerprint(form,overrides={}){
 const values=[...new FormData(form)].map(([name,current])=>{
  const value=Object.hasOwn(overrides,name)?String(overrides[name]):current;
  return [name,value instanceof File?(value.name?{name:value.name,size:value.size,type:value.type,lastModified:value.lastModified}:null):value];
 });
 // Screenshot files are staged outside the native file input. Their stable
 // editor IDs also survive an upload that succeeds before a later save fails.
 if(form._screenshots)values.push(["screenshots",form._screenshots.map(shot=>[shot.id,shot.alt])]);
 return JSON.stringify(values);
}
