import { NextRequest, NextResponse } from "next/server";

export const runtime = "nodejs";
const cookieName = "market_session";
const cookieOptions = { httpOnly: true, sameSite: "lax" as const, secure: process.env.NODE_ENV === "production", path: "/", maxAge: 86400 };

async function proxy(request: NextRequest, context: { params: Promise<{ path: string[] }> }) {
  const { path } = await context.params;
  const endpoint = path.join("/");
  if (!["GET", "HEAD"].includes(request.method)) {
    const origin = request.headers.get("origin");
    if (origin) {
      try {
        if (new URL(origin).host !== request.headers.get("host")) return NextResponse.json({ error: "forbidden origin" }, { status: 403 });
      } catch { return NextResponse.json({ error: "forbidden origin" }, { status: 403 }); }
    }
  }
  if (endpoint === "auth/logout" && request.method === "POST") {
    const response = NextResponse.json({ ok: true });
    response.cookies.set(cookieName, "", { ...cookieOptions, maxAge: 0 });
    return response;
  }
  const target = new URL("/api/" + path.map(encodeURIComponent).join("/"), process.env.BACKEND_URL ?? "http://127.0.0.1:8080");
  target.search = request.nextUrl.search;
  const headers = new Headers();
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("content-type", contentType);
  const shop = request.headers.get("x-shop-id");
  if (shop && /^\d+$/.test(shop)) headers.set("x-shop-id", shop);
  // IP клиента для лимитов бэкенда; без него все посетители выглядели бы как один адрес сервера Next.
  const clientIp = request.headers.get("x-forwarded-for")?.split(",").at(-1)?.trim();
  if (clientIp) headers.set("x-real-ip", clientIp);
  const token = request.cookies.get(cookieName)?.value;
  if (token) headers.set("authorization", "Bearer " + token);
  try {
    const upstream = await fetch(target, {
      method: request.method, headers,
      body: ["GET", "HEAD"].includes(request.method) ? undefined : await request.arrayBuffer(),
      cache: "no-store", signal: AbortSignal.timeout(40000),
    });
    if (endpoint === "auth/login" && upstream.ok) {
      const data = await upstream.json();
      const response = NextResponse.json({ user: data.user });
      response.cookies.set(cookieName, data.token, cookieOptions);
      return response;
    }
    const response = new NextResponse(upstream.status === 204 ? null : await upstream.arrayBuffer(), { status: upstream.status });
    response.headers.set("content-type", upstream.headers.get("content-type") ?? "application/json");
    response.headers.set("cache-control", upstream.headers.get("cache-control") ?? "no-store");
    response.headers.set("x-content-type-options", "nosniff");
    if (upstream.status === 401) response.cookies.set(cookieName, "", { ...cookieOptions, maxAge: 0 });
    return response;
  } catch {
    return NextResponse.json({ error: "backend unavailable" }, { status: 502 });
  }
}
export { proxy as GET, proxy as POST, proxy as PATCH, proxy as DELETE };
