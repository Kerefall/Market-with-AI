"use client";

import Image from "next/image";
import { ImageIcon } from "lucide-react";

export function ProductPhoto({ photo, name, natural = false }: { photo: string; name: string; natural?: boolean }) {
  return (
    <div className={"shop-product-photo relative flex aspect-4/3 items-center justify-center overflow-hidden rounded-lg bg-muted" + (natural && photo ? " is-natural" : "")}>
      {photo ? (
        <div className="shop-product-photo-content">
          <Image
            key={photo}
            src={photo}
            alt={name}
            width={600}
            height={800}
            unoptimized
          />
        </div>
      ) : (
        <span className="flex items-center gap-2 text-sm text-muted-foreground">
          <ImageIcon aria-hidden="true" className="size-4" />
          Нет фото
        </span>
      )}
    </div>
  );
}
