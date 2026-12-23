const locales=['zh-cn','en','ja','ko','de','fr','es','pt-br','it','ru'];
const localeCodes={'zh-cn':'zh-CN','pt-br':'pt-BR'};
function languageSearch(locale,interfaceOnly=false){
 const query=new URLSearchParams(location.search);
 if(interfaceOnly)query.set('ui_locale',locale);else query.delete('ui_locale');
 return query.size?'?'+query:'';
}
export function pathLocale(){const first=location.pathname.split('/')[1]?.toLowerCase();return locales.includes(first)?localeCodes[first]||first:''}
export function routeParts(){
 if(location.hash.startsWith('#/'))return location.hash.slice(2).split('/');
 const parts=location.pathname.split('/').filter(Boolean);
 if(!locales.includes(parts[0]?.toLowerCase()))return parts[0]==='admin'?['admin']:parts[0]==='account'?['account']:['home'];
 if(parts.length===1)return ['home'];
 if(parts[1]!=='products')return ['home'];
 const slug=parts[2]||'';
 if(parts[3]==='download')return ['download',slug];
 if(parts[3]==='docs')return ['docs',slug,parts[4]||''];
 return ['product',slug];
}
export function publicRouteURL(parts,locale='zh-CN'){
 if(!locales.includes(String(locale).toLowerCase()))return null;
 const base='/'+locale.toLowerCase()+'/';
 if(parts[0]==='home')return base;
 if(['product','download','docs'].includes(parts[0])&&parts[1]){
  const slug=encodeURIComponent(decodeURIComponent(parts[1]));
  return base+'products/'+slug+(parts[0]==='download'?'/download':parts[0]==='docs'?'/docs'+(parts[2]?'/'+encodeURIComponent(decodeURIComponent(parts[2])):''):'');
 }
 return null;
}
export function checkoutPath(productSlug,versionID,periods){
 return ["checkout",encodeURIComponent(productSlug),versionID,periods].join("/");
}
export function storefrontURL(parts,locale){
 const preview=new URLSearchParams(location.search).get('preview')==='sandbox'?'?preview=sandbox':'';
 const canonical=publicRouteURL(parts,locale);
 if(canonical)return canonical+preview;
 const query=locales.includes(String(locale).toLowerCase())?preview:languageSearch(locale,true);
 return '/'+query+'#/'+parts.join('/');
}
function rewriteAnchor(link,locale){
 const href=link.getAttribute('href')||'';
 if(!href.startsWith('#/'))return;
 const parts=href.slice(2).split('/');
 try{
  if(pathLocale()||!locales.includes(String(locale).toLowerCase())||publicRouteURL(parts,locale))
   link.setAttribute('href',storefrontURL(parts,locale));
 }catch{}
}
export function updatePublicLinks(root,locale){
 const brand=root.querySelector('.site-header .brand');if(brand)brand.setAttribute('href',storefrontURL(['home'],locale));
 for(const link of root.querySelectorAll('a[href^="#/"]'))rewriteAnchor(link,locale);
}
export function updatePublicLinksIn(nodes,locale){
 for(const node of nodes){
  if(!node||node.nodeType!==1||!node.isConnected)continue;
  if(node.matches('.site-header .brand'))node.setAttribute('href',storefrontURL(['home'],locale));
  if(node.matches('a[href^="#/"]'))rewriteAnchor(node,locale);
  const brand=node.querySelector?.('.site-header .brand');if(brand)brand.setAttribute('href',storefrontURL(['home'],locale));
  for(const link of node.querySelectorAll?.('a[href^="#/"]')||[])rewriteAnchor(link,locale);
 }
}
export function migratePublicHash(locale){
 if(!location.hash.startsWith('#/'))return false;
 let url;try{url=publicRouteURL(location.hash.slice(2).split('/'),locale)}catch{return false}
 if(!url)return false;
 location.replace(url+languageSearch(locale));return true;
}
export function changePublicLanguage(locale){
 const native=locales.includes(String(locale).toLowerCase());
 if(!pathLocale()){
  if(new URLSearchParams(location.search).has('ui_locale'))history.replaceState(null,'',location.pathname+languageSearch(locale,!native)+location.hash);
  return false;
 }
 const url=publicRouteURL(routeParts(),locale);if(!url){location.assign('/'+languageSearch(locale,true)+'#/'+routeParts().join('/'));return true;}
 location.assign(url+languageSearch(locale));return true;
}
