import { api } from "./api";
let session = "";
export function shopSession() {
  if (typeof window === "undefined") return "";
  if (session) return session;
  try {
    const saved = sessionStorage.getItem("market-analytics-session");
    session =
      saved && /^[0-9a-f-]{36}$/.test(saved) ? saved : crypto.randomUUID();
    sessionStorage.setItem("market-analytics-session", session);
  } catch {
    session = crypto.randomUUID();
  }
  return session;
}
export function recordShopEvent(
  shopId: string,
  event: "view" | "cart" | "checkout",
) {
  if (!/^\d+$/.test(shopId)) return;
  void api("/catalog/events", {
    method: "POST",
    body: JSON.stringify({
      shop_id: Number(shopId),
      session_id: shopSession(),
      event,
    }),
  }).catch(() => {});
}
