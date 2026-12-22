"use client";
import Image from "next/image";
import Link from "next/link";
import { ChevronRight, Store } from "lucide-react";
import { useEffect, useState } from "react";
import { useSeeded } from "./store-seed";
import { api } from "@/lib/api";
import { storeLink } from "@/lib/shopping";

type Shop = {
  id: number;
  name: string;
  logo_url: string;
  image_url: string;
  products_count: number;
};
function productsLabel(count: number) {
  const form = new Intl.PluralRules("ru-RU").select(count);
  return (
    count +
    (form === "one" ? " товар" : form === "few" ? " товара" : " товаров")
  );
}

export function OtherShops({ current }: { current?: string }) {
  const [shops, setShops] = useState<Shop[]>(
    useSeeded<Shop[]>("/catalog/shops?limit=100") ?? [],
  );
  useEffect(() => {
    const controller = new AbortController();
    // Раздел дополнительный: если список не загрузился, страница работает без него.
    api<Shop[]>("/catalog/shops?limit=100", { signal: controller.signal })
      .then(setShops)
      .catch(() => {});
    return () => controller.abort();
  }, []);
  const others = shops.filter((shop) => String(shop.id) !== current).slice(0, 8);
  if (!others.length) return null;
  return (
    <section>
      <h2 className="shop-section-title">Другие магазины</h2>
      <div className="shop-category-rail">
        {others.map((shop) => {
          const image = shop.logo_url || shop.image_url;
          return (
            <Link
              key={shop.id}
              href={storeLink("/catalog/home", String(shop.id))}
            >
              <span className="shop-category-image">
                {image ? (
                  <Image
                    src={image}
                    alt=""
                    fill
                    unoptimized
                    sizes="45px"
                    className="object-cover"
                  />
                ) : (
                  <Store size={24} aria-hidden="true" />
                )}
              </span>
              <span className="min-w-0">
                <span className="block break-words">{shop.name}</span>
                <small className="shop-muted">
                  {productsLabel(shop.products_count)}
                </small>
              </span>
              <ChevronRight size={16} aria-hidden="true" />
            </Link>
          );
        })}
      </div>
    </section>
  );
}
