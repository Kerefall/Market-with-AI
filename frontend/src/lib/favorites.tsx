"use client";
import {
  createContext,
  useContext,
  useEffect,
  useState,
  useSyncExternalStore,
  type ReactNode,
} from "react";
import { api, ApiError } from "./api";
import { useMarket } from "./market-store";
type Favorites = {
  ids: string[];
  pending: boolean;
  error: string;
  toggle: (id: string) => Promise<void>;
};
const Context = createContext<Favorites>({
  ids: [],
  pending: false,
  error: "",
  toggle: async () => {},
});
const empty: string[] = [];
let previous: string | null | undefined;
let cached = empty;
function read() {
  try {
    const raw = localStorage.getItem("market-favorites-v2:guest");
    if (raw !== previous) {
      previous = raw;
      const value = JSON.parse(raw ?? "[]");
      cached = Array.isArray(value)
        ? value
            .filter(
              (v): v is string => typeof v === "string" && /^\d+$/.test(v),
            )
            .slice(0, 200)
        : empty;
    }
  } catch {}
  return cached;
}
function subscribe(callback: () => void) {
  window.addEventListener("storage", callback);
  window.addEventListener("market-favorites-change", callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener("market-favorites-change", callback);
  };
}
export function FavoritesProvider({ children }: { children: ReactNode }) {
  const { user, ready } = useMarket();
  const userId = user?.id;
  const [server, setServer] = useState<{
    userId: number;
    ids: string[];
  } | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const guest = useSyncExternalStore(subscribe, read, () => empty);
  useEffect(() => {
    if (!ready || !userId) return;
    const controller = new AbortController();
    (async () => {
      // Избранное гостя переносим в аккаунт; снятые с продажи товары API не примет, их пропускаем.
      const saved = read();
      if (saved.length) {
        const results = await Promise.allSettled(
          saved.map((id) => api("/buyer/favorites/" + id, { method: "POST" })),
        );
        const failed = saved.filter((_, i) => {
          const result = results[i];
          return (
            result.status === "rejected" &&
            !(result.reason instanceof ApiError && result.reason.status < 500)
          );
        });
        localStorage.setItem("market-favorites-v2:guest", JSON.stringify(failed));
        window.dispatchEvent(new Event("market-favorites-change"));
      }
      const ids = await api<number[]>("/buyer/favorites", {
        signal: controller.signal,
      });
      setServer({ userId, ids: ids.map(String) });
    })()
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [ready, userId]);
  const ids = !ready ? empty : userId ? (server?.userId === userId ? server.ids : empty) : guest;
  async function toggle(id: string) {
    if (pending) return;
    setPending(true);
    setError("");
    try {
      const has = ids.includes(id);
      if (userId)
        await api("/buyer/favorites/" + id, {
          method: has ? "DELETE" : "POST",
        });
      const next = has ? ids.filter((item) => item !== id) : [...ids, id];
      if (userId) setServer({ userId, ids: next });
      else {
        localStorage.setItem("market-favorites-v2:guest", JSON.stringify(next));
        window.dispatchEvent(new Event("market-favorites-change"));
      }
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось изменить избранное.",
      );
    } finally {
      setPending(false);
    }
  }
  return (
    <Context.Provider value={{ ids, pending, error, toggle }}>
      {children}
    </Context.Provider>
  );
}
export function useFavorites() {
  return useContext(Context);
}
