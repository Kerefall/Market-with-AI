import type { Metadata } from "next";
import { StoreHome } from "@/components/catalog/home";
import { StoreSeedProvider } from "@/components/catalog/store-seed";
import { storeSeed } from "@/lib/store-seed";
import { shopMetadata } from "@/lib/seo";

export async function generateMetadata({
  searchParams,
}: PageProps<"/catalog/home">): Promise<Metadata> {
  return shopMetadata((await searchParams).shop, "/catalog/home");
}
export default async function Page({
  searchParams,
}: PageProps<"/catalog/home">) {
  return (
    <StoreSeedProvider seed={await storeSeed(await searchParams)}>
      <StoreHome />
    </StoreSeedProvider>
  );
}
