import { changesCatalog, isPublicCatalog } from "./public-catalog";

export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
    public retryAfter?: number,
  ) {
    super(message);
  }
}

const messages: Record<string, string> = {
  "content changed since review":
    "Автор изменил запись, пока вы её смотрели. Список обновлён: проверьте новую версию.",
  "invalid complaint": "Опишите проблему в комментарии, до 1000 символов.",
  "complaint target not found": "Этой записи уже нет на витрине.",
  "complaint already resolved": "Эту жалобу уже разобрали. Список обновлён.",
  "draft cannot be moderated": "Это черновик: продавец ещё не отправил его на проверку.",
  "image must be uploaded to the site": "Загрузите изображение файлом: ссылки на другие сайты не принимаются.",
  "image storage limit reached": "Достигнут лимит загрузки изображений. Попробуйте завтра.",
  "image dimensions are too large": "Изображение слишком большое. Уменьшите его размеры.",
  "unsupported image type": "Файл не похож на изображение PNG, JPG или WebP.",
  "product fields are too long": "Слишком длинный текст в карточке. Сократите его.",
  "shop fields are too long": "Слишком длинный текст в профиле магазина. Сократите его.",
  "not enough stock": "На складе недостаточно товара.",
  "stock changed while editing": "Пока вы правили товар, часть остатка купили. Обновите страницу и проверьте количество.",
 "order must be paid before fulfillment": "Дождитесь оплаты заказа перед сборкой или отправкой.",
  "promo code already exists": "Промокод с таким кодом уже существует.",
  "invalid promotion fields": "Проверьте условия и период действия промокода.",
  "invalid merchandising fields": "Укажите название и выберите товары.",
  "select products from your shop": "Выберите товары из текущего магазина.",
  "invalid discount period or percent":
    "Проверьте размер скидки и даты её действия.",
  "invalid or expired reset token":
    "Ссылка недействительна или срок её действия истёк. Запросите новое письмо.",
  "current password is incorrect": "Текущий пароль указан неверно.",
  "checkout request does not match":
    "Данные оформления изменились. Проверьте заказ и повторите попытку.",
  "invalid checkout request":
    "Не удалось определить запрос оформления. Обновите страницу.",
  "online payment is not configured":
    "Онлайн-оплата временно недоступна. Заказ сохранён.",
  "payment provider unavailable":
    "Платёжный сервис временно недоступен. Статус можно проверить повторно.",
  "payment verification failed": "Не удалось подтвердить оплату этого заказа.",
  "invalid transaction id": "Не удалось определить платёж.",
  "payment is not required for this order": "Оплата не требуется.",
  "order not found": "Заказ не найден.",
  "bad customer_email": "Проверьте email получателя.",
  "customer data is too long":
    "Имя, телефон или адрес слишком длинные. Сократите их.",
  "price must be between 0 and 1000000000":
    "Укажите цену от 0 до 1 000 000 000 ₽.",
  "cost must be between 0 and 1000000000":
    "Укажите себестоимость от 0 до 1 000 000 000 ₽.",
  "stock must be between 0 and 1000000":
    "Укажите остаток от 0 до 1 000 000 шт.",
  "image url must start with / or http":
    "Ссылка на изображение должна начинаться с http.",
  "invalid value": "Проверьте введённые данные: одно из значений недопустимо.",
  "order is cancelled": "Заказ отменён.",
  "order is already paid": "Заказ уже оплачен.",
  "some products are unavailable":
    "Часть товаров больше недоступна. Корзину нужно обновить.",
  "backend unavailable": "Сервер недоступен. Попробуйте позже.",
  "invalid email or password":
    "Неверная почта или пароль. Если аккаунта ещё нет, зарегистрируйтесь.",
  "AI is not configured": "ИИ пока не подключён.",
  "email already taken": "Этот email уже зарегистрирован.",
  "user not found": "Пользователь не найден.",
  "sku already exists": "Товар с таким артикулом уже существует.",
  "create a shop first": "Сначала создайте магазин в разделе «Мои магазины».",
  "image is too large": "Размер изображения превышает 8 МБ.",
  "variant has active orders":
    "Вариант входит в активный заказ. Его можно удалить после завершения или отмены заказа.",
  "product variant is required": "Выберите вариант товара.",
  "image generation is not configured":
    "Распознавание фото пока недоступно: на сервере не настроена модель с поддержкой изображений.",
  "daily AI request limit reached": "Дневной лимит обращений к Люсе исчерпан.",
  "promo code is unavailable or conditions are not met":
    "Промокод недоступен или условия скидки не выполнены.",
  "cannot change your own access": "Нельзя изменить доступ своего аккаунта.",
  "last administrator cannot be disabled":
    "Нельзя отключить последнего администратора.",
  "AI provider error": "Не удалось получить ответ ИИ. Попробуйте позже.",
};

function request(path: string, options: RequestInit) {
  const headers = new Headers(options.headers);
  if (
    typeof window !== "undefined" &&
    /^\/(shop(?:$|[/?])|seller\/|ai\/)/.test(path)
  ) {
    try {
      const shop = localStorage.getItem("market-shop-id");
      if (shop) headers.set("x-shop-id", shop);
    } catch {}
  }
  if (
    typeof window !== "undefined" &&
    !headers.has("x-market-side") &&
    /^\/(catalog|buyer)(\/|$)/.test(window.location.pathname)
  )
    headers.set("x-market-side", "store");
  if (options.body && !(options.body instanceof FormData))
    headers.set("content-type", "application/json");
  return fetch("/api" + path, {
    ...options,
    headers,
    credentials: "same-origin",
    cache: "no-store",
  });
}

function toError(response: Response, data: { error?: unknown }) {
  const raw = String(data.error ?? "");
  const retrySeconds = Number(response.headers.get("retry-after"));
  const retryAfter =
    Number.isFinite(retrySeconds) && retrySeconds > 0
      ? Math.ceil(retrySeconds)
      : undefined;
  const message =
    messages[raw] ??
    (response.status === 429
      ? retryAfter
        ? `Слишком много запросов. Повторите через ${retryAfter} сек.`
        : "Слишком много запросов. Попробуйте позже."
      : undefined) ??
    (raw.includes("email") && raw.includes("already")
      ? "Этот email уже зарегистрирован."
      : response.status === 401
        ? "Войдите в аккаунт."
        : response.status === 403
          ? "Недостаточно прав для этого действия."
          : response.status === 404
            ? "Данные не найдены."
            : response.status === 409
              ? "Данные изменились. Обновите страницу и попробуйте снова."
              : "Не удалось выполнить запрос. Проверьте данные и попробуйте снова.");
  return new ApiError(message, response.status, retryAfter);
}

type Early = Record<string, { at: number; response: Promise<Response> }>;

// Ответ, запрошенный до загрузки скриптов (early-requests.ts). Каждый используется один раз.
function takeEarly(path: string, options: RequestInit) {
  const early = (window as unknown as { __early?: Early }).__early;
  const found = early?.[path];
  if (!found || options.headers) return undefined;
  delete early[path];
  return Date.now() - found.at < 15_000 ? found.response : undefined;
}

// Витрину запоминаем на полминуты: повторный переход открывается сразу.
// Любое действие, меняющее товары, магазины или заказы, очищает запомненное.
const remembered = new Map<string, { at: number; data: Promise<unknown> }>();
const rememberFor = 30_000;

// Данные, которые пришли вместе со страницей.
export function rememberPublic(data: Record<string, unknown>) {
  for (const [path, value] of Object.entries(data))
    if (!remembered.has(path))
      remembered.set(path, { at: Date.now(), data: Promise.resolve(value) });
}

// Заранее отправленные запросы относились к другому магазину.
export function dropEarly() {
  delete (window as unknown as { __early?: Early }).__early;
}

function endpointOf(path: string) {
  const url = new URL(path.slice(1), "http://x/");
  return { endpoint: url.pathname.slice(1), search: url.searchParams };
}

export async function api<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
  if (typeof window === "undefined") return send<T>(path, options);
  const { endpoint, search } = endpointOf(path);
  if (options.method && options.method !== "GET") {
    try {
      return await send<T>(path, options);
    } finally {
      if (changesCatalog(endpoint)) remembered.clear();
    }
  }
  if (!isPublicCatalog(endpoint, search)) return send<T>(path, options);
  let entry = remembered.get(path);
  if (!entry || Date.now() - entry.at > rememberFor) {
    // Без signal: ответом может пользоваться не только тот, кто запросил первым.
    const created = {
      at: Date.now(),
      data: send<unknown>(path, { ...options, signal: undefined }),
    };
    created.data.catch(() => {
      if (remembered.get(path) === created) remembered.delete(path);
    });
    remembered.set(path, created);
    entry = created;
  }
  const data = (await entry.data) as T;
  options.signal?.throwIfAborted();
  return data;
}

async function send<T>(path: string, options: RequestInit): Promise<T> {
  const early =
    typeof window !== "undefined" && !options.method
      ? await takeEarly(path, options)?.catch(() => undefined)
      : undefined;
  const response = early ?? (await request(path, options));
  if (response.status === 204) return undefined as T;
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw toError(response, data);
  return data as T;
}

// Ответ по частям (text/event-stream): onDelta получает куски текста, результат — последнее событие.
// Если сервер ответил обычным JSON, возвращает его целиком.
export async function apiStream<T>(
  path: string,
  body: unknown,
  onDelta: (part: string) => void,
): Promise<T> {
  const response = await request(path, {
    method: "POST",
    headers: { accept: "text/event-stream" },
    body: JSON.stringify(body),
  });
  if (
    !response.ok ||
    !response.body ||
    !response.headers.get("content-type")?.startsWith("text/event-stream")
  ) {
    const data = await response.json().catch(() => ({}));
    if (!response.ok) throw toError(response, data);
    return data as T;
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  let result: T | undefined;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const events = buffer.split("\n\n");
    buffer = events.pop() ?? "";
    for (const event of events) {
      if (!event.startsWith("data: ")) continue;
      const data = JSON.parse(event.slice(6));
      if (data.error)
        throw new ApiError(
          "Не удалось сохранить ответ. Попробуйте ещё раз.",
          500,
        );
      if (typeof data.delta === "string") onDelta(data.delta);
      else result = data as T;
    }
  }
  if (!result)
    throw new ApiError("Связь прервалась. Попробуйте ещё раз.", 502);
  return result;
}

export async function uploadImage(value: string) {
  if (!value.startsWith("data:")) return value;
  const blob = await (await fetch(value)).blob();
  const form = new FormData();
  form.set("file", blob, "image");
  const result = await api<{ url: string }>("/uploads", {
    method: "POST",
    body: form,
  });
  return result.url;
}
