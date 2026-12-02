"use client";

import Link from "next/link";
import Image from "next/image";
import {
  ArrowRight,
  ChevronLeft,
  ChevronRight,
  ArrowUpRight,
} from "lucide-react";
import { useRef } from "react";
import { Button } from "@/components/ui/button";
import { useMarket } from "@/lib/market-store";
import { storeLink } from "@/lib/shopping";
import { ImagePlaceholder, ProductCard } from "./storefront-ui";

export function StoreHome() {
  const { profile, products, categoryOptions, ready } = useMarket();
  const rail = useRef<HTMLDivElement>(null);
  if (!ready) return null;
  return (
    <div className="shop-home">
      <section className="shop-hero">
        <div className="shop-hero-copy">
          <h1>
            Дома
            <br />
            по-своему
          </h1>
          <p>Керамика, текстиль и подарки от небольших магазинов</p>
          <Button asChild>
            <Link href={storeLink("/catalog", profile.id)}>
              Перейти в каталог
              <ArrowRight size={14} />
            </Link>
          </Button>
        </div>
        <div className="shop-hero-image">
          <Image
            src="/images/storefront/home-editorial.webp"
            alt="Керамика и текстиль в тёплом домашнем интерьере"
            fill
            sizes="(max-width: 700px) 100vw, 60vw"
            loading="eager"
            className="object-cover"
          />
          <Button asChild variant="outline">
            <Link href={storeLink("/catalog", profile.id)}>
              Смотреть магазин
              <ArrowUpRight size={16} />
            </Link>
          </Button>
        </div>
      </section>
      <section>
        <div className="shop-section-heading">
          <h2>Выбрали для вас</h2>
          <div className="shop-rail-controls">
            <Button
              variant="outline"
              size="icon-sm"
              aria-label="Предыдущие товары"
              onClick={() =>
                rail.current?.scrollBy({ left: -420, behavior: "smooth" })
              }
            >
              <ChevronLeft size={15} />
            </Button>
            <Button
              variant="outline"
              size="icon-sm"
              aria-label="Следующие товары"
              onClick={() =>
                rail.current?.scrollBy({ left: 420, behavior: "smooth" })
              }
            >
              <ChevronRight size={15} />
            </Button>
          </div>
        </div>
        <div ref={rail} className="shop-product-rail">
          {products.slice(0, 12).map((product) => (
            <ProductCard key={product.id} product={product} />
          ))}
          {!products.length && (
            <p className="shop-muted">
              В магазине ещё нет опубликованных товаров.
            </p>
          )}
        </div>
      </section>
      <section>
        <h2 className="shop-section-title">По категориям</h2>
        <div className="shop-category-rail">
          {categoryOptions
            .filter((category) => !category.parent_id)
            .map((category) => (
              <Link
                key={category.id}
                href={
                  storeLink("/catalog", profile.id) +
                  (profile.id ? "&" : "?") +
                  "category=" +
                  category.id
                }
              >
                <span className="shop-category-image">
                  <ImagePlaceholder />
                </span>
                {category.name}
              </Link>
            ))}
        </div>
      </section>
      <section className="shop-store-banner">
        <div>
          <Image
            src="/images/storefront/studio.webp"
            alt="Коллекция керамической посуды"
            fill
            sizes="(max-width: 700px) 100vw, 35vw"
            className="object-cover"
          />
        </div>
        <div>
          <span className="shop-muted">Магазин на market</span>
          <h2>{profile.name || "Магазин"}</h2>
          {profile.description && <p>{profile.description}</p>}
          <Button asChild>
            <Link href={storeLink("/catalog", profile.id)}>
              Открыть магазин
              <ArrowRight size={14} />
            </Link>
          </Button>
        </div>
      </section>
    </div>
  );
}
