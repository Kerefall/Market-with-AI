"use client";
import Image from "next/image";
import { Send, Plus, Trash2 } from "lucide-react";
import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { api } from "@/lib/api";
import { useMarket } from "@/lib/market-store";
import { PageHeader, Panel } from "./seller-ui";
type Conversation = { id: number; title: string; updated_at: string };
type Message = { id?: number; role: "user" | "assistant"; content: string };
export function AssistantChat({ compact = false }: { compact?: boolean }) {
  const { profile } = useMarket();
  return <ChatView key={profile.id ?? "empty"} compact={compact} />;
}
function ChatView({ compact }: { compact: boolean }) {
  const { hasShop } = useMarket();
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [selected, setSelected] = useState<number>();
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [loading, setLoading] = useState(false);
  const [provider, setProvider] = useState("");
  const end = useRef<HTMLDivElement>(null);
  const load = useCallback(async () => {
    if (!hasShop) return;
    const data = await api<Conversation[]>("/ai/conversations");
    setConversations(data);
  }, [hasShop]);
  useEffect(() => {
    if (!hasShop) return;
    const controller = new AbortController();
    api<Conversation[]>("/ai/conversations", { signal: controller.signal })
      .then(setConversations)
      .catch((e) => {
        if (!controller.signal.aborted) setError(e.message);
      });
    return () => controller.abort();
  }, [hasShop]);
  useEffect(() => {
    if (!messages.length) return;
    end.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [messages, pending]);
  async function open(id: number) {
    if (pending) return;
    setLoading(true);
    setError("");
    try {
      setMessages(
        await api<Message[]>("/ai/conversations/" + id + "/messages"),
      );
      setSelected(id);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось открыть диалог.");
    } finally {
      setLoading(false);
    }
  }
  async function send(e: FormEvent) {
    e.preventDefault();
    if (!text.trim() || pending) return;
    const message = text.trim();
    setPending(true);
    setError("");
    try {
      const reply = await api<{
        conversation_id: number;
        content: string;
        provider: string;
      }>("/ai/chat", {
        method: "POST",
        body: JSON.stringify({ conversation_id: selected, message }),
      });
      setSelected(reply.conversation_id);
      setMessages((current) => [
        ...current,
        { role: "user", content: message },
        { role: "assistant", content: reply.content },
      ]);
      setProvider(reply.provider);
      setText("");
      await load();
    } catch (e) {
      setError(
        e instanceof Error ? e.message : "Не удалось отправить сообщение.",
      );
    } finally {
      setPending(false);
    }
  }
  async function remove(id: number) {
    if (pending) return;
    setPending(true);
    setError("");
    try {
      await api("/ai/conversations/" + id, { method: "DELETE" });
      if (selected === id) {
        setSelected(undefined);
        setMessages([]);
      }
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось удалить диалог.");
    } finally {
      setPending(false);
    }
  }
  const chat = (
    <section
      className={
        "seller-panel seller-chat " + (compact ? "seller-chat-compact" : "")
      }
      aria-label="Чат с Люсей"
    >
      <div className="seller-chat-header">
        <h2 className="font-semibold">ИИ-помощник Люся</h2>
        {provider === "mock" && (
          <small className="seller-muted">Сводка по данным магазина</small>
        )}
      </div>
      <div
        className={
          "seller-chat-messages " +
          (!messages.length ? "items-center justify-center" : "")
        }
        role="log"
        aria-label="Сообщения"
      >
        {loading ? (
          <p role="status">Загрузка диалога...</p>
        ) : messages.length ? (
          messages.map((message, index) => (
            <div
              className={"lucy-message lucy-message-" + message.role}
              key={message.id ?? index}
            >
              <strong>{message.role === "user" ? "Вы" : "Люся"}</strong>
              <p>{message.content}</p>
            </div>
          ))
        ) : (
          <Image
            src="/images/lucy-robot.png"
            alt="Робот Люся"
            width={1199}
            height={1312}
            className={
              compact
                ? "h-64 w-full max-w-64 object-contain"
                : "h-[440px] w-full max-w-[400px] object-contain"
            }
            unoptimized
          />
        )}
        {pending && (
          <p role="status" className="seller-muted">
            Люся отвечает...
          </p>
        )}
        <div ref={end} />
      </div>
      {error && (
        <p role="alert" className="px-4 pb-2 text-sm text-destructive">
          {error}
        </p>
      )}
      <form className="seller-chat-compose" onSubmit={send}>
        <Input
          value={text}
          onChange={(e) => setText(e.target.value)}
          maxLength={2000}
          placeholder="Напишите Люсе..."
          aria-label="Сообщение Люсе"
          disabled={pending || !hasShop}
        />
        <Button
          size="icon"
          type="submit"
          disabled={pending || !text.trim() || !hasShop}
          aria-label="Отправить сообщение"
        >
          <Send size={17} />
        </Button>
      </form>
    </section>
  );
  if (compact) return chat;
  return (
    <>
      <PageHeader
        eyebrow="ИИ-помощник"
        title="Люся"
        description="Помощник по карточкам, остаткам и аналитике магазина."
      />
      <div className="seller-chat-layout">
        {chat}
        <aside>
          <Panel title="История диалогов">
            <div className="p-4">
              <Button
                variant="outline"
                disabled={pending}
                onClick={() => {
                  setSelected(undefined);
                  setMessages([]);
                  setText("");
                  setError("");
                }}
              >
                <Plus size={16} />
                Новый диалог
              </Button>
              <div className="lucy-history">
                {conversations.map((item) => (
                  <div
                    key={item.id}
                    className={selected === item.id ? "is-active" : ""}
                  >
                    <button
                      disabled={pending}
                      onClick={() => void open(item.id)}
                    >
                      {item.title}
                      <small>
                        {new Date(item.updated_at).toLocaleDateString("ru-RU")}
                      </small>
                    </button>
                    <button
                      disabled={pending}
                      aria-label={"Удалить диалог: " + item.title}
                      onClick={() => void remove(item.id)}
                    >
                      <Trash2 size={14} />
                    </button>
                  </div>
                ))}
              </div>
            </div>
          </Panel>
        </aside>
      </div>
    </>
  );
}
