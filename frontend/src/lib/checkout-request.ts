let current: { fingerprint: string; request_id: string } | null = null;
const key = "market-checkout-request";
export async function checkoutRequestId(payload: string) {
  const digest = await crypto.subtle.digest(
    "SHA-256",
    new TextEncoder().encode(payload),
  );
  const fingerprint = Array.from(new Uint8Array(digest), (v) =>
    v.toString(16).padStart(2, "0"),
  ).join("");
  try {
    const saved = sessionStorage.getItem(key);
    if (saved) current = JSON.parse(saved);
  } catch {}
  if (current?.fingerprint !== fingerprint) {
    current = { fingerprint, request_id: crypto.randomUUID() };
    try {
      sessionStorage.setItem(key, JSON.stringify(current));
    } catch {}
  }
  return current!.request_id;
}
export function clearCheckoutRequest() {
  current = null;
  try {
    sessionStorage.removeItem(key);
  } catch {}
}
