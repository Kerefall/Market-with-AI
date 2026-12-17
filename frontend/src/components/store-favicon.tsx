"use client";

import { useEffect } from "react";

const defaultIcon = "/images/brand/market-icon.svg";
const sellerIcon = "/images/brand/market-icon-green.svg";

export function StoreFavicon({
  logo,
  scope,
}: {
  logo?: string;
  scope: "seller" | "catalog";
}) {
  useEffect(() => {
    let active = true;
    let href = scope === "seller" ? sellerIcon : defaultIcon;
    let image: HTMLImageElement | undefined;
    function updateIcon() {
      const icon =
        document.head.querySelector<HTMLLinkElement>('link[rel="icon"]');
      if (icon && icon.getAttribute("href") !== href) {
        icon.setAttribute("href", href);
      }
    }

    // Next.js обновляет head при навигации; сохраняем значок выбранного магазина.
    const observer = new MutationObserver(updateIcon);
    observer.observe(document.head, {
      childList: true,
      subtree: true,
      attributes: true,
      attributeFilter: ["href", "rel"],
    });
    updateIcon();

    if (scope === "catalog" && logo) {
      image = new window.Image();
      image.crossOrigin = "anonymous";
      image.onload = () => {
        if (!active || !image?.naturalWidth || !image.naturalHeight) return;
        try {
          const canvas = document.createElement("canvas");
          canvas.width = canvas.height = 128;
          const context = canvas.getContext("2d");
          if (!context) return;
          context.beginPath();
          context.roundRect(0, 0, 128, 128, 20);
          context.clip();
          const size = Math.min(image.naturalWidth, image.naturalHeight);
          // Кадрируем логотип по центру так же, как квадратные значки в интерфейсе.
          context.drawImage(
            image,
            (image.naturalWidth - size) / 2,
            (image.naturalHeight - size) / 2,
            size,
            size,
            0,
            0,
            128,
            128,
          );
          href = canvas.toDataURL("image/png");
        } catch {
          href = logo;
        }
        updateIcon();
      };
      image.onerror = () => {
        if (!active) return;
        href = logo;
        updateIcon();
      };
      image.src = logo;
    }

    return () => {
      active = false;
      if (image) {
        image.onload = null;
        image.onerror = null;
      }
      observer.disconnect();
      const icon =
        document.head.querySelector<HTMLLinkElement>('link[rel="icon"]');
      if (icon?.getAttribute("href") === href) {
        icon.setAttribute("href", defaultIcon);
      }
    };
  }, [logo, scope]);

  return null;
}
