import type { MetadataRoute } from "next";
import { siteUrl } from "@/lib/seo";

export default function robots(): MetadataRoute.Robots {
  return {
    rules: {
      userAgent: "*",
      allow: ["/", "/api/uploads/"],
      disallow: [
        "/api/",
        "/admin",
        "/seller",
        "/catalog/cart",
        "/catalog/checkout",
        "/catalog/orders",
        "/catalog/profile",
        "/catalog/favorites",
        "/reset-password",
      ],
    },
    sitemap: new URL("/sitemap.xml", siteUrl).href,
  };
}
