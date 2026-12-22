import { SignedIn } from "@/components/catalog/signed-in";
import { Favorites } from "@/components/catalog/favorites";
export default function Page() {
  return <SignedIn title="Войдите, чтобы сохранять избранное"><Favorites /></SignedIn>;
}
