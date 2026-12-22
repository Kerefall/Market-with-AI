import { after, NextRequest, NextResponse } from "next/server";
import { revalidateTag } from "next/cache";
import { isIP } from "node:net";
import { catalogTag, changesCatalog, isPublicCatalog } from "@/lib/public-catalog";

export const runtime = "nodejs";
// Покупатель и кабинет входят отдельно: вход продавцом не подменяет покупателя на витрине.
const staffCookie = "market_session";
const buyerCookie = "market_buyer_session";
const cookieOptions = {
  httpOnly: true,
  sameSite: "lax" as const,
  secure: process.env.NODE_ENV === "production",
  path: "/",
  maxAge: 86400,
};

const passiveJobsInterval = 60_000;
const actionJobsInterval = 5_000;
let lastJobs = 0;
let jobsScheduled = false;

// На Vercel у API нет постоянных фоновых задач: письма, возвраты и автоотмену запускаем после ответа.
// Успешные действия на сайте запускают их не чаще раза в пять секунд, просмотры и статистика — раза в минуту.
function runJobsAfter(method: string, endpoint: string) {
  const secret = process.env.CRON_SECRET;
  if (!secret) return;
  const passive =
    ["GET", "HEAD"].includes(method) || endpoint === "catalog/events";
  if (jobsScheduled) return;
  if (passive && Date.now() - lastJobs < passiveJobsInterval) return;
  jobsScheduled = true;
  after(async () => {
    const wait = lastJobs + actionJobsInterval - Date.now();
    if (wait > 0) await new Promise((resolve) => setTimeout(resolve, wait));
    // Сбрасываем до запроса: действие, совершённое во время обработки, запланирует следующую.
    jobsScheduled = false;
    lastJobs = Date.now();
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
  const onStorefront = request.headers.get("x-market-side") === "store";
  // На витрине без входа покупателя действует кабинетный вход: продавец смотрит свой магазин.
  const cookieName =
    onStorefront && request.cookies.has(buyerCookie) ? buyerCookie : staffCookie;
  // Выход на витрине завершает оба входа, иначе вместо покупателя сразу показался бы продавец.
  const signOut = (response: NextResponse, both = onStorefront) => {
    for (const name of both ? [buyerCookie, staffCookie] : [cookieName])
      response.cookies.set(name, "", { ...cookieOptions, maxAge: 0 });
    return response;
  };
  if (endpoint === "auth/logout" && request.method === "POST")
    return signOut(NextResponse.json({ ok: true }));
  const token = request.cookies.get(cookieName)?.value;
  // Без входа ответ известен заранее: сервер ради него не беспокоим.
  if (endpoint === "me" && request.method === "GET" && !token)
    return NextResponse.json({ error: "unauthorized" }, { status: 401, headers: { "cache-control": "no-store" } });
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
  // Vercel сам переписывает x-real-ip. Общий секрет доказывает API, что адрес передал сайт, а не посетитель.
  if (process.env.VERCEL && process.env.CRON_SECRET) {
    const ip = request.headers.get("x-real-ip")?.trim();
    if (ip && isIP(ip)) {
      headers.set("x-client-ip", ip);
      headers.set("x-client-ip-secret", process.env.CRON_SECRET);
    }
  }
  const contentType = request.headers.get("content-type");
  if (contentType) headers.set("content-type", contentType);
  // Просьба отвечать по частям (чат Люси).
  if (request.headers.get("accept") === "text/event-stream")
    headers.set("accept", "text/event-stream");
  const shop = request.headers.get("x-shop-id");
  if (shop && /^\d+$/.test(shop)) headers.set("x-shop-id", shop);
  if (token) headers.set("authorization", "Bearer " + token);
  try {
    // Публичная витрина хранится рядом с сайтом: отдаём её сразу, даже если сервер и база «уснули».
    // Ответ старше минуты обновляется в фоне, любое изменение через сайт сбрасывает его немедленно.
    const shared = request.method === "GET" && isPublicCatalog(endpoint, request.nextUrl.searchParams);
    const upstream = await fetch(target, shared ? {
      next: { revalidate: 60, tags: [catalogTag] },
      signal: AbortSignal.timeout(90000),
    } : {
      method: request.method,
      headers,
      body: ["GET", "HEAD"].includes(request.method)
        ? undefined
        : await request.arrayBuffer(),
      cache: "no-store",
      // Уснувший бесплатный сервис Render отвечает на первый запрос примерно через минуту.
      signal: AbortSignal.timeout(90000),
    });
    if (upstream.ok && !["GET", "HEAD"].includes(request.method) && changesCatalog(endpoint))
      revalidateTag(catalogTag, { expire: 0 });
    if (upstream.ok) runJobsAfter(request.method, endpoint);
    // Выход на всех устройствах завершает и этот сеанс.
    if (endpoint === "me/sessions/revoke" && upstream.ok)
      return signOut(NextResponse.json({ ok: true }));
    // Смена email завершает прежние сессии: новый токен кладём в cookie, странице его не показываем.
    if (endpoint === "me" && request.method === "PATCH" && upstream.ok) {
      const { token: next, ...user } = await upstream.json();
      const response = NextResponse.json(user);
      if (next) response.cookies.set(cookieName, next, cookieOptions);
      return response;
    }
    if (
      (endpoint === "auth/login" || endpoint === "me/password") &&
      upstream.ok
    ) {
      const data = await upstream.json();
      const response = NextResponse.json({ user: data.user });
      if (endpoint === "me/password")
        response.cookies.set(cookieName, data.token, cookieOptions);
      else if (data.user.role === "buyer")
        response.cookies.set(buyerCookie, data.token, cookieOptions);
      else {
        response.cookies.set(staffCookie, data.token, cookieOptions);
        // Продавец вошёл через форму покупателя: на витрине должен быть именно он.
        if (onStorefront)
          response.cookies.set(buyerCookie, "", { ...cookieOptions, maxAge: 0 });
      }
      return response;
    }
    const streamed = upstream.headers
      .get("content-type")
      ?.startsWith("text/event-stream");
    const response = new NextResponse(
      upstream.status === 204
        ? null
        : streamed
          ? upstream.body
          : await upstream.arrayBuffer(),
      { status: upstream.status },
    );
    response.headers.set(
      "content-type",
      upstream.headers.get("content-type") ?? "application/json",
    );
    response.headers.set(
      "cache-control",
      // Имя загруженного фото не повторяется, поэтому его можно хранить на ближайшем к посетителю сервере.
      endpoint.startsWith("uploads/") && upstream.ok
        ? "public, max-age=86400, s-maxage=86400, stale-while-revalidate=604800"
        : (upstream.headers.get("cache-control") ?? "no-store"),
    );
    response.headers.set("x-content-type-options", "nosniff");
    const retryAfter = upstream.headers.get("retry-after");
    if (retryAfter) response.headers.set("retry-after", retryAfter);
    if (endpoint === "auth/password/reset" && upstream.ok)
      return signOut(response, true);
    // Неверный пароль при входе прежний вход не отменяет.
    if (upstream.status === 401 && endpoint !== "auth/login")
      return signOut(response, false);
    return response;
  } catch {
    return NextResponse.json({ error: "backend unavailable" }, { status: 502 });
  }
}
export { proxy as GET, proxy as POST, proxy as PATCH, proxy as DELETE };
