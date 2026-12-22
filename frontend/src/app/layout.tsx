import "@/components/ui/controls.css";
import type { Metadata } from "next";
import { siteUrl } from "@/lib/seo";
import "./globals.css";
import "./market-font.css";

export const metadata: Metadata = {
  metadataBase: siteUrl,
  title: { default: "Market — маркетплейс с ИИ-помощником", template: "%s | Market" },
  description:
    "Маркетплейс с ИИ-помощником Люсей для покупателей и продавцов.",
  icons: { icon: "/images/brand/market-icon.svg" },
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="ru">
      <head>
        <link
          rel="preload"
          href="/fonts/manrope-variable.woff2"
          as="font"
          type="font/woff2"
          crossOrigin="anonymous"
        />
      </head>
      <body className="bg-white font-sans text-gray-900">{children}</body>
    </html>
  );
}
