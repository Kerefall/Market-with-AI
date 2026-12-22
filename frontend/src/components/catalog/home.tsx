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
import { OtherShops } from "./other-shops";
import { ReportButton } from "./report-button";
import { StoreSkeleton } from "./store-skeleton";
import { EmptyState, ImagePlaceholder, ProductCard } from "./storefront-ui";

export function StoreHome() {
  const { profile, products, categoryOptions, storeReady, hasShop } = useMarket();
  const rail = useRef<HTMLDivElement>(null);
  const description = profile.description.trim();
  if (!storeReady) return <StoreSkeleton />;
  if (!hasShop) return <EmptyState title="Магазин не найден" />;
  function categoryPhoto(id: number) {
    return products.find((product) => {
      if (!product.photo) return false;
      let category = categoryOptions.find(
        (item) => item.name === product.category,
      );
      const visited = new Set<number>();
      while (category && !visited.has(category.id)) {
        if (category.id === id) return true;
        visited.add(category.id);
        category = categoryOptions.find(
          (item) => item.id === category?.parent_id,
        );
      }
      return false;
    })?.photo;
  }
  return (
    <div className="shop-home">
      <section className="shop-hero">
        <div className="shop-hero-copy">
          <h1>{profile.name || "Мой магазин"}</h1>
          <p className={description ? undefined : "is-placeholder"}>
            {description || "Описание магазина"}
          </p>
          <Button asChild>
            <Link href={storeLink("/catalog", profile.id)}>
              Перейти в каталог
              <ArrowRight size={14} />
            </Link>
          </Button>
        </div>
        <div className="shop-hero-image">
          {profile.heroImage ? (
            <Image
              src={profile.heroImage}
              unoptimized
              alt={"Главное изображение магазина «" + profile.name + "»"}
              fill
              sizes="(max-width: 700px) 100vw, 60vw"
              loading="eager"
              className="object-cover"
            />
          ) : (
            <div className="shop-home-media-placeholder">Картинка на главной</div>
          )}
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
          {products.length > 0 && <div className="shop-rail-controls">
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
          </div>}
        </div>
        {products.length > 0 ? <div ref={rail} className="shop-product-rail">
          {products.slice(0, 12).map((product) => (
            <ProductCard key={product.id} product={product} />
          ))}
        </div> : (
          <div className="shop-home-empty-products">
            <EmptyState title="В каталоге пока пусто">
              <p className="shop-muted">Здесь появятся товары магазина.</p>
            </EmptyState>
          </div>
        )}
      </section>
      {categoryOptions.some((category) => !category.parent_id) && (
        <section>
          <h2 className="shop-section-title">По категориям</h2>
          <div className="shop-category-rail">
            {categoryOptions
              .filter((category) => !category.parent_id)
              .map((category) => {
                const photo = categoryPhoto(category.id);
                return (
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
                      {photo ? (
                        <Image
                          src={photo}
                          alt=""
                          fill
                          unoptimized
                          sizes="45px"
                          className="object-cover"
                        />
                      ) : (
                        <ImagePlaceholder />
                      )}
                    </span>
                    {category.name}
                  </Link>
                );
              })}
          </div>
        </section>
      )}
      <OtherShops current={profile.id} />
      <section className="shop-store-banner">
        <div>
          {profile.footerImage ? (
            <Image
              src={profile.footerImage}
              unoptimized
              alt={"О магазине «" + profile.name + "»"}
              fill
              sizes="(max-width: 700px) 100vw, 35vw"
              className="object-cover"
            />
          ) : (
            <div className="shop-home-media-placeholder">Картинка в нижнем блоке</div>
          )}
        </div>
        <div>
          <span className="shop-muted">Магазин на market</span>
          <h2>{profile.name || "Магазин"}</h2>
          <p className={description ? undefined : "is-placeholder"}>
            {description || "Описание магазина"}
          </p>
          <Button asChild>
            <Link href={storeLink("/catalog", profile.id)}>
              Открыть магазин
              <ArrowRight size={14} />
            </Link>
          </Button>
          {profile.id && <ReportButton kind="shop" id={profile.id} />}
        </div>
      </section>
    </div>
  );
}
