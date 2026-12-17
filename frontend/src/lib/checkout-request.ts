const current = new Map<string, { fingerprint: string; request_id: string }>();
const storageKey = (userId?: number) => "market-checkout-request-v2:" + (userId ? "user:" + userId : "guest");
export async function checkoutRequestId(payload: string, userId?: number) {
  const key = storageKey(userId);
  const digest = await crypto.subtle.digest("SHA-256", new TextEncoder().encode(payload));
  const fingerprint = Array.from(new Uint8Array(digest), (v) => v.toString(16).padStart(2, "0")).join("");
  try {
    const saved = sessionStorage.getItem(key);
    if (saved) current.set(key, JSON.parse(saved));
  } catch {}
  let request = current.get(key);
  if (request?.fingerprint !== fingerprint) {
    request = { fingerprint, request_id: crypto.randomUUID() };
    current.set(key, request);
    try { sessionStorage.setItem(key, JSON.stringify(request)); } catch {}
  }
  return request!.request_id;
}
export function clearCheckoutRequest(userId?: number) {
  const key = storageKey(userId);
  current.delete(key);
  try { sessionStorage.removeItem(key); } catch {}
}
