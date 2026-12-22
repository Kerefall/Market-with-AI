import type { Metadata } from "next";
import { catalogTag } from "./public-catalog";

// Адрес сайта для ссылок в поиске и мессенджерах. На Vercel основной домен известен из окружения.
export const siteUrl = new URL(
  process.env.SITE_URL ??
    (process.env.VERCEL_PROJECT_PRODUCTION_URL
      ? "https://" + process.env.VERCEL_PROJECT_PRODUCTION_URL
      : "http://localhost:3000"),
);

// Данные для заголовков страниц. Если API не ответил, страница открывается с общим заголовком.
export async function publicData<T>(path: string, timeout = 5000): Promise<T | null> {
  try {
    const response = await fetch(
      new URL("/api" + path, process.env.BACKEND_URL ?? "http://127.0.0.1:8080"),
      { next: { revalidate: 60, tags: [catalogTag] }, signal: AbortSignal.timeout(timeout) },
    );
    return response.ok ? ((await response.json()) as T) : null;
  } catch {
    return null;
  }
}

function short(text: string) {
  const line = text.replace(/\s+/g, " ").trim();
  return line.length > 160 ? line.slice(0, 157).trimEnd() + "..." : line;
}

export function pageMetadata(
  title: string,
  description: string,
  path: string,
  image?: string,
): Metadata {
  const text = short(description);
  return {
    title,
    description: text,
    alternates: { canonical: path },
    openGraph: {
      title,
      description: text,
      url: path,
      siteName: "Market",
      locale: "ru_RU",
      type: "website",
      // Мессенджеры не показывают SVG.
      images: [
        image && !/\.svg$/i.test(image) ? image : "/images/lucy-robot.png",
      ],
    },
  };
}

type PublicShop = {
  name: string;
  description: string;
  hero_image_url?: string;
  logo_url?: string;
};
export async function shopMetadata(
  shop: string | string[] | undefined,
  path: string,
  prefix = "",
): Promise<Metadata> {
  const id = typeof shop === "string" && /^\d+$/.test(shop) ? shop : "";
  const data = id ? await publicData<PublicShop>("/catalog/shops/" + id) : null;
  if (!data)
    return pageMetadata(
      prefix || "Главная",
      "Маркетплейс с ИИ-помощником Люсей: подбор товаров, отзывы и быстрый заказ.",
      path,
    );
  return pageMetadata(
    prefix ? prefix + ": " + data.name : data.name,
    data.description || "Магазин «" + data.name + "» на Market.",
    path + "?shop=" + id,
    data.hero_image_url || data.logo_url,
  );
}
