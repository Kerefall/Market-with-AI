"use client";

import Image from "next/image";
import Link from "next/link";
import { useEffect, useState } from "react";
import { ArrowRight } from "lucide-react";
import { api } from "@/lib/api";
import { useMarket } from "@/lib/market-store";
import { useSeeded } from "./store-seed";
import { storeLink } from "@/lib/shopping";

export type CatalogCollection = {
  id: number;
  name: string;
  cover_image_url: string;
  product_count: number;
};

export function useCatalogCollections(shop?: string) {
  const [result, setResult] = useState<{
    shop: string;
    items: CatalogCollection[];
    error: string;
  } | null>(null);
  const seeded = useSeeded<CatalogCollection[]>("/catalog/shops/" + shop + "/collections");
  useEffect(() => {
    if (!shop) return;
    const controller = new AbortController();
    api<CatalogCollection[]>("/catalog/shops/" + shop + "/collections", {
      signal: controller.signal,
    })
      .then((items) => {
        if (!controller.signal.aborted) setResult({ shop, items, error: "" });
      })
      .catch((error) => {
        if (!controller.signal.aborted)
          setResult({
            shop,
            items: [],
            error:
              error instanceof Error
                ? error.message
                : "Не удалось загрузить подборки.",
          });
      });
    return () => controller.abort();
  }, [shop]);
  const current =
    result?.shop === shop ? result : shop && seeded ? { items: seeded, error: "" } : null;
  return {
    items: current?.items ?? [],
    loading: Boolean(shop && !current),
    error: current?.error ?? "",
  };
}

export function CatalogCollections() {
  const { profile } = useMarket();
  const { items } = useCatalogCollections(profile.status === "approved" ? profile.id : undefined);
  if (!items.length) return null;
  return (
    <div className="shop-catalog-banners">
      {items.map((item, index) => {
        const single = items.length % 2 === 1 && index === items.length - 1;
        const large = single || index % 4 === 0 || index % 4 === 3;
        return (
          <Link
            className={
              (large ? "shop-banner-large" : "shop-banner-small") +
              (single ? " shop-banner-single" : "")
            }
            href={storeLink("/catalog/collections/" + item.id, profile.id)}
            key={item.id}
          >
            {item.cover_image_url && (
              <Image
                src={item.cover_image_url}
                alt=""
                fill
                sizes="(max-width: 700px) 50vw, 35vw"
                unoptimized
                className="shop-collection-cover"
              />
            )}
            <span>
              <span className="shop-collection-title">
                <small>Подборка</small>
                <strong>{item.name}</strong>
              </span>
              <span className="shop-banner-link">
                Смотреть товары <ArrowRight size={14} />
              </span>
            </span>
          </Link>
        );
      })}
    </div>
  );
}
