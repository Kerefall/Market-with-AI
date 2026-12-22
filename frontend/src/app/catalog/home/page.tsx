import type { Metadata } from "next";
import { StoreHome } from "@/components/catalog/home";
import { shopMetadata } from "@/lib/seo";

export async function generateMetadata({
  searchParams,
}: PageProps<"/catalog/home">): Promise<Metadata> {
  return shopMetadata((await searchParams).shop, "/catalog/home");
}
export default function Page() {
  return <StoreHome />;
}
