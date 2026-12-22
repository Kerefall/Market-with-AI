import { firstPage } from "./catalog-query";

// Запросы витрины уходят, пока браузер ещё качает скрипты сайта. Готовые ответы забирает api().
// Ключ — точный адрес запроса: если адрес не совпал, api() просто запросит данные сам.
export const earlyRequests = `(function(){try{
var e=window.__early={},q=new URLSearchParams(location.search),s=q.get("shop"),m=location.pathname.match(/^\\/catalog\\/(\\d+)$/);
function g(p){e[p]={at:Date.now(),response:fetch("/api"+p,{headers:{"x-market-side":"store"},credentials:"same-origin",cache:"no-store"})};e[p].response.catch(function(){})}
g("/me");g("/catalog/categories");
if(m)g("/catalog/products/"+m[1]);
if(/^\\d+$/.test(s||"")){g("/catalog/shops/"+s);g("/catalog/categories?shop_id="+s);g(${JSON.stringify(firstPage("SHOP"))}.replace("SHOP",s))}
}catch(_){}})()`;
