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
import { api, apiStream } from "@/lib/api";
import { useMarket } from "@/lib/market-store";
import { LucyDots } from "./lucy-status";
import { PageHeader, Panel } from "./seller-ui";
type Conversation = { id: number; title: string; updated_at: string };
type Message = { id?: number; role: "user" | "assistant"; content: string };
const starters = [
  "Как идут продажи за неделю?",
  "Какие товары заканчиваются?",
  "Что лучше поставить на скидку?",
];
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
  async function send(value: string) {
    const message = value.trim();
    if (!message || pending) return;
    const previous = messages;
    setPending(true);
    setError("");
    setText("");
    setMessages([...previous, { role: "user", content: message }]);
    try {
      let written = "";
      const reply = await apiStream<{
        conversation_id: number;
        content: string;
        provider: string;
      }>("/ai/chat", { conversation_id: selected, message }, (part) => {
        written += part;
        setMessages([
          ...previous,
          { role: "user", content: message },
          { role: "assistant", content: written },
        ]);
      });
      // Итоговый текст заменяет набранный: при сбое модели посередине это будет сводка магазина.
      setSelected(reply.conversation_id);
      setMessages([
        ...previous,
        { role: "user", content: message },
        { role: "assistant", content: reply.content },
      ]);
      setProvider(reply.provider);
    } catch (e) {
      // Вопрос возвращаем в поле, чтобы его не пришлось набирать заново.
      setMessages(previous);
      setText(message);
      setError(
        e instanceof Error ? e.message : "Не удалось отправить сообщение.",
      );
      return;
    } finally {
      setPending(false);
    }
    // Ответ уже на экране: сбой обновления истории его не отменяет.
    await load().catch(() => {});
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
        {["mock", "fallback"].includes(provider) && (
          <small className="seller-muted">Сводка по данным магазина</small>
        )}
      </div>
      <div
        className="seller-chat-messages"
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
          <div className={"lucy-welcome" + (compact ? " is-compact" : "")}>
            <Image
              src="/images/lucy-robot.webp"
              alt="Робот Люся"
              width={1199}
              height={1312}
              className={compact ? "h-20 w-auto" : "h-48 w-auto"}
              unoptimized
            />
            <div className="lucy-message lucy-message-assistant">
              <strong>Люся</strong>
              {compact ? (
                <p>
                  Привет! Я Люся, ваш помощник. Расскажу о заказах, выручке и
                  остатках, напишу текст для товара или акции.
                </p>
              ) : (
                <>
                  <p>Привет! Я Люся, ваш помощник по магазину. Вот что я умею:</p>
                  <ul>
                    <li>рассказать о заказах и выручке за неделю;</li>
                    <li>подсказать, что заканчивается и что продаётся лучше всего;</li>
                    <li>написать текст для товара или акции;</li>
                    <li>
                      в карточке товара — составить описание, в том числе по фото,
                      и предложить цену.
                    </li>
                  </ul>
                </>
              )}
            </div>
            {hasShop && (
              <div className="lucy-starters">
                {starters.slice(0, compact ? 2 : 3).map((question) => (
                  <button
                    key={question}
                    type="button"
                    onClick={() => void send(question)}
                  >
                    {question}
                  </button>
                ))}
              </div>
            )}
          </div>
        )}
        {pending && messages.at(-1)?.role !== "assistant" && (
          <p role="status" className="lucy-status is-pending">
            <LucyDots />
            Люся печатает...
          </p>
        )}
        <div ref={end} />
      </div>
      {error && (
        <p role="alert" className="px-4 pb-2 text-sm text-destructive">
          {error}
        </p>
      )}
      <form
        className="seller-chat-compose"
        onSubmit={(event: FormEvent) => {
          event.preventDefault();
          void send(text);
        }}
      >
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
