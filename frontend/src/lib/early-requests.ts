// Запросы уходят, пока браузер ещё качает скрипты сайта. Готовые ответы забирает api().
// Ключ — точный адрес запроса: если адрес не совпал, api() просто запросит данные сам.
const start = `var e=window.__early={};function g(p,h){e[p]={at:Date.now(),response:fetch("/api"+p,{headers:h,credentials:"same-origin",cache:"no-store"})};e[p].response.catch(function(){})}`;

// Товары и магазин приходят вместе со страницей, отдельно узнаём только, кто вошёл.
export const earlyStore = `(function(){try{${start}g("/me",{"x-market-side":"store"})}catch(_){}})()`;

export const earlySeller = `(function(){try{${start}
var s=localStorage.getItem("market-shop-id"),h=s?{"x-shop-id":s}:{};
g("/me",{});g("/shops",{});g("/catalog/categories",{});
if(s){g("/shop",h);["products","orders","stock-movements"].forEach(function(n){g("/seller/"+n+"?limit=100&offset=0",h)});g("/seller/analytics?days=7",h)}
}catch(_){}})()`;
