import { after, NextRequest, NextResponse } from "next/server";
import { isIP } from "node:net";

export const runtime = "nodejs";
const cookieName = "market_session";
const cookieOptions = {
  httpOnly: true,
  sameSite: "lax" as const,
  secure: process.env.NODE_ENV === "production",
  path: "/",
  maxAge: 86400,
};

const jobsInterval = 60_000;
let lastJobs = 0;

// На Vercel у API нет постоянных фоновых задач: письма, возвраты и автоотмену запускаем после ответа.
// Действия на сайте запускают их сразу, просмотры и статистика — не чаще раза в минуту.
function runJobsAfter(method: string, endpoint: string) {
  const secret = process.env.CRON_SECRET;
  if (!secret) return;
  const passive =
    ["GET", "HEAD"].includes(method) || endpoint === "catalog/events";
  if (passive && Date.now() - lastJobs < jobsInterval) return;
  lastJobs = Date.now();
  after(async () => {
    try {
      const response = await fetch(
        new URL("/internal/jobs", process.env.BACKEND_URL),
        {
          method: "POST",
          headers: { authorization: "Bearer " + secret },
          cache: "no-store",
          signal: AbortSignal.timeout(60000),
        },
      );
      if (!response.ok) console.error("jobs: ответ", response.status);
    } catch (error) {
      console.error("jobs:", error);
    }
  });
}

async function proxy(
  request: NextRequest,
  context: { params: Promise<{ path: string[] }> },
) {
  const { path } = await context.params;
  const endpoint = path.join("/");
  if (!["GET", "HEAD"].includes(request.method)) {
    const origin = request.headers.get("origin");
    if (origin) {
      try {
        if (new URL(origin).host !== request.headers.get("host"))
          return NextResponse.json(
            { error: "forbidden origin" },
            { status: 403 },
          );
      } catch {
        return NextResponse.json(
          { error: "forbidden origin" },
          { status: 403 },
        );
      }
    }
  }
  if (endpoint === "auth/logout" && request.method === "POST") {
    const response = NextResponse.json({ ok: true });
    response.cookies.set(cookieName, "", { ...cookieOptions, maxAge: 0 });
    return response;
  }
  runJobsAfter(request.method, endpoint);
  const target = new URL(
    "/api/" + path.map(encodeURIComponent).join("/"),
    process.env.BACKEND_URL ?? "http://127.0.0.1:8080",
  );
  target.search = request.nextUrl.search;
  const headers = new Headers();
  // Включать только за прокси, который перезаписывает этот заголовок адресом клиента.
  const ipHeader = process.env.TRUST_PROXY_IP_HEADER?.toLowerCase();
  if (ipHeader === "x-real-ip" || ipHeader === "x-forwarded-for") {
    const ip = request.headers.get(ipHeader)?.trim();
    if (ip && isIP(ip)) headers.set("x-real-ip", ip);
  }
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("content-type", contentType);
  const shop = request.headers.get("x-shop-id");
  if (shop && /^\d+$/.test(shop)) headers.set("x-shop-id", shop);
  const token = request.cookies.get(cookieName)?.value;
  if (token) headers.set("authorization", "Bearer " + token);
  try {
    const upstream = await fetch(target, {
      method: request.method,
      headers,
      body: ["GET", "HEAD"].includes(request.method)
        ? undefined
        : await request.arrayBuffer(),
      cache: "no-store",
      // Уснувший бесплатный сервис Render отвечает на первый запрос примерно через минуту.
      signal: AbortSignal.timeout(90000),
    });
    if (
      (endpoint === "auth/login" || endpoint === "me/password") &&
      upstream.ok
    ) {
      const data = await upstream.json();
      const response = NextResponse.json({ user: data.user });
      response.cookies.set(cookieName, data.token, cookieOptions);
      return response;
    }
    const response = new NextResponse(
      upstream.status === 204 ? null : await upstream.arrayBuffer(),
      { status: upstream.status },
    );
    response.headers.set(
      "content-type",
      upstream.headers.get("content-type") ?? "application/json",
    );
    response.headers.set(
      "cache-control",
      upstream.headers.get("cache-control") ?? "no-store",
    );
    response.headers.set("x-content-type-options", "nosniff");
    const retryAfter = upstream.headers.get("retry-after");
    if (retryAfter) response.headers.set("retry-after", retryAfter);
    if (
      upstream.status === 401 ||
      (endpoint === "auth/password/reset" && upstream.ok)
    )
      response.cookies.set(cookieName, "", { ...cookieOptions, maxAge: 0 });
    return response;
  } catch {
    return NextResponse.json({ error: "backend unavailable" }, { status: 502 });
  }
}
export { proxy as GET, proxy as POST, proxy as PATCH, proxy as DELETE };
