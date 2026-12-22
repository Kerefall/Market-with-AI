"use client";
import {
  createContext,
  useContext,
  useEffect,
  useState,
  type ReactNode,
} from "react";
import { api, ApiError } from "./api";
import { useMarket } from "./market-store";
import { useSignIn } from "./sign-in";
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
let waiting = "";
export function FavoritesProvider({ children }: { children: ReactNode }) {
  const { user, ready } = useMarket();
  const userId = user?.id;
  const [server, setServer] = useState<{
    userId: number;
    ids: string[];
  } | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const signIn = useSignIn();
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
  const ids = ready && userId && server?.userId === userId ? server.ids : empty;
  async function toggle(id: string) {
    if (!ready || (userId && server?.userId !== userId && !error)) {
      // Ещё не знаем, кто вошёл и что у него в избранном: выполним сразу, как узнаем.
      waiting = id;
      return;
    }
    if (pending) return;
    if (!userId) {
      // Выбор гостя сохраняем: после входа он попадёт в избранное аккаунта.
      try {
        localStorage.setItem("market-favorites-v2:guest", JSON.stringify([...new Set([...read(), id])]));
      } catch {}
      signIn();
      return;
    }
    setPending(true);
    setError("");
    try {
      const has = ids.includes(id);
      await api("/buyer/favorites/" + id, {
        method: has ? "DELETE" : "POST",
      });
      const next = has ? ids.filter((item) => item !== id) : [...ids, id];
      setServer({ userId, ids: next });
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось изменить избранное.",
      );
    } finally {
      setPending(false);
    }
  }
  useEffect(() => {
    if (!waiting || !ready || (userId && server?.userId !== userId)) return;
    const id = waiting;
    waiting = "";
    queueMicrotask(() => void toggle(id));
  });
  return (
    <Context.Provider value={{ ids, pending, error, toggle }}>
      {children}
    </Context.Provider>
  );
}
export function useFavorites() {
  return useContext(Context);
}
