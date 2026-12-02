export class ApiError extends Error {
  constructor(
    message: string,
    public status: number,
  ) {
    super(message);
  }
}

const messages: Record<string, string> = {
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
  "order is cancelled": "Заказ отменён.",
  "order is already paid": "Заказ уже оплачен.",
  "some products are unavailable":
    "Часть товаров больше недоступна. Корзину нужно обновить.",
  "backend unavailable": "Сервер недоступен. Попробуйте позже.",
  "invalid email or password": "Проверьте email и пароль.",
  "email already taken": "Этот email уже зарегистрирован.",
  "user not found": "Пользователь не найден.",
  "sku already exists": "Товар с таким артикулом уже существует.",
  "not enough stock": "На складе недостаточно товара.",
  "create a shop first": "Сначала создайте магазин в разделе «Мои магазины».",
  "unsupported image type": "Выберите изображение PNG, JPG или WebP.",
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

export async function api<T>(
  path: string,
  options: RequestInit = {},
): Promise<T> {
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
  if (options.body && !(options.body instanceof FormData))
    headers.set("content-type", "application/json");
  const response = await fetch("/api" + path, {
    ...options,
    headers,
    credentials: "same-origin",
    cache: "no-store",
  });
  if (response.status === 204) return undefined as T;
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    const raw = String(data.error ?? "");
    const message =
      messages[raw] ??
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
    throw new ApiError(message, response.status);
  }
  return data as T;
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
