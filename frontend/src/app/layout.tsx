import "@/components/ui/controls.css";
import type { Metadata } from "next";
import "./globals.css";
import "./market-font.css";

export const metadata: Metadata = {
  title: "Маркетплейс с ИИ-помощником",
  description: "Командный проект: маркетплейс с ИИ-помощником для продавцов.",
  icons: { icon: "/images/brand/market-icon.svg" },
};

export default function RootLayout({ children }: LayoutProps<"/">) {
  return (
    <html lang="ru">
      <body className="bg-white font-sans text-gray-900">{children}</body>
    </html>
  );
}
