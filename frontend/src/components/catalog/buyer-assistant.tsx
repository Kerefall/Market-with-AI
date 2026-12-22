"use client";

import Image from "next/image";
import Link from "next/link";
import { Dialog, Tooltip } from "radix-ui";
import {
  ArrowUp,
  ArrowLeftRight,
  Gift,
  Sparkles,
  SquarePen,
  X,
} from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { api } from "@/lib/api";
import { formatPrice } from "@/lib/market-store";

type AssistantProduct = {
  id: number;
  name: string;
  price: number;
  original_price?: number;
  photo: string;
};
type Message = {
  id: number;
  role: "user" | "assistant";
  text: string;
  products?: AssistantProduct[];
};
const starters = [
  { title: "Что умеет Люся", prompt: "Что ты умеешь?", icon: Sparkles },
  { title: "Подбери подарок", prompt: "Помоги подобрать подарок", icon: Gift },
  {
    title: "Сравни товары",
    prompt: "Помоги сравнить товары",
    icon: ArrowLeftRight,
  },
];

// Сервер хранит не диалог, а только каталог: историю передаём с каждым запросом.
const historyLimit = 12;

export function BuyerAssistant({
  shopId,
  ready,
}: {
  shopId?: string;
  ready: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const [pending, setPending] = useState(false);
  const nextId = useRef(0);
  const [error, setError] = useState("");
  const request = useRef<AbortController | null>(null);
  const end = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);

  useEffect(() => () => request.current?.abort(), []);
  useEffect(() => {
    if (open && messages.length)
      end.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [open, messages, pending, error]);

  async function ask(history: Message[]) {
    const controller = new AbortController();
    request.current = controller;
    setError("");
    setPending(true);
    try {
      const reply = await api<{ text: string; products: AssistantProduct[] }>(
        "/catalog/assistant",
        {
          method: "POST",
          signal: controller.signal,
          body: JSON.stringify({
            shop_id: Number(shopId) || 0,
            messages: history
              .slice(-historyLimit)
              .map(({ role, text }) => ({ role, text })),
          }),
        },
      );
      if (controller.signal.aborted) return;
      setMessages([
        ...history,
        {
          id: nextId.current++,
          role: "assistant",
          text: reply.text,
          products: reply.products,
        },
      ]);
    } catch (reason) {
      if (controller.signal.aborted) return;
      setError(
        reason instanceof Error
          ? reason.message
          : "Не удалось получить ответ. Попробуйте ещё раз.",
      );
    } finally {
      if (!controller.signal.aborted) setPending(false);
    }
  }
  function send(value: string) {
    const message = value.trim();
    if (!message || pending) return;
    const history: Message[] = [
      ...messages,
      { id: nextId.current++, role: "user", text: message },
    ];
    setMessages(history);
    setText("");
    void ask(history);
    input.current?.focus();
  }
  function submit(event: FormEvent) {
    event.preventDefault();
    send(text);
  }
  function reset() {
    request.current?.abort();
    setError("");
    setMessages([]);
    setText("");
    setPending(false);
    input.current?.focus();
  }

  return (
    <Dialog.Root open={open} onOpenChange={setOpen}>
      <Dialog.Trigger asChild>
        <button
          type="button"
          className="shop-lucy-trigger"
          disabled={!ready}
          aria-label="ИИ-помощник Люся"
        >
          <Sparkles aria-hidden="true" />
          <span>Люся</span>
        </button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="shop-lucy-overlay" />
        <Dialog.Content className="store-theme shop-lucy-panel">
          <header className="shop-lucy-header">
            <Dialog.Title>
              <Sparkles size={18} aria-hidden="true" />
              ИИ-помощник Люся
            </Dialog.Title>
            <div>
              {messages.length > 0 && (
                <Tooltip.Provider delayDuration={250}>
                  <Tooltip.Root>
                    <Tooltip.Trigger asChild>
                      <button
                        type="button"
                        aria-label="Новый диалог"
                        className="shop-lucy-new-chat"
                        onClick={reset}
                      >
                        <SquarePen size={19} aria-hidden="true" />
                      </button>
                    </Tooltip.Trigger>
                    <Tooltip.Portal>
                      <Tooltip.Content
                        className="store-theme shop-lucy-tooltip"
                        side="bottom"
                        sideOffset={8}
                        collisionPadding={12}
                      >
                        Новый диалог
                      </Tooltip.Content>
                    </Tooltip.Portal>
                  </Tooltip.Root>
                </Tooltip.Provider>
              )}
              <Dialog.Close asChild>
                <button type="button" aria-label="Закрыть чат">
                  <X size={22} aria-hidden="true" />
                </button>
              </Dialog.Close>
            </div>
          </header>
          <Dialog.Description className="sr-only">
            Помощник по выбору товаров. Задайте вопрос или выберите одну из
            подсказок.
          </Dialog.Description>
          {messages.length === 0 ? (
            <div className="shop-lucy-start">
              <div className="shop-lucy-welcome">
                <Image
                  src="/images/lucy-robot.webp"
                  alt="Робот Люся"
                  width={150}
                  height={180}
                  unoptimized
                />
                <h2>Привет, я Люся</h2>
                <p>Чем могу помочь?</p>
              </div>
              <section className="shop-lucy-starters" aria-label="Начнём">
                <h3>Начнём</h3>
                <div>
                  {starters.map(({ title, prompt, icon: Icon }) => (
                    <button
                      key={title}
                      type="button"
                      onClick={() => send(prompt)}
                    >
                      <Icon size={20} aria-hidden="true" />
                      <span>{title}</span>
                    </button>
                  ))}
                </div>
              </section>
            </div>
          ) : (
            <div
              className="shop-lucy-messages"
              role="log"
              aria-label="Переписка с Люсей"
              aria-live="polite"
              aria-relevant="additions text"
            >
              {messages.map((message) => (
                <article
                  className={"shop-lucy-message is-" + message.role}
                  key={message.id}
                >
                  <span className="shop-lucy-author">
                    {message.role === "user" ? "Вы" : "Люся"}
                  </span>
                  <p>{message.text}</p>
                  {!!message.products?.length && (
                    <ul className="shop-lucy-products">
                      {message.products.map((product) => (
                        <li key={product.id}>
                          <Link
                            href={"/catalog/" + product.id}
                            onClick={() => setOpen(false)}
                          >
                            {product.photo ? (
                              <Image
                                src={product.photo}
                                alt=""
                                width={56}
                                height={56}
                                unoptimized
                              />
                            ) : (
                              <span className="shop-lucy-no-photo" />
                            )}
                            <span>
                              <span>{product.name}</span>
                              <strong>
                                {formatPrice(product.price)}
                                {!!product.original_price && (
                                  <del>
                                    {formatPrice(product.original_price)}
                                  </del>
                                )}
                              </strong>
                            </span>
                          </Link>
                        </li>
                      ))}
                    </ul>
                  )}
                </article>
              ))}
              {pending && (
                <div
                  className="shop-lucy-typing"
                  role="status"
                  aria-label="Люся печатает"
                >
                  <span />
                  <span />
                  <span />
                </div>
              )}
              {error && (
                <div role="alert" className="shop-lucy-error">
                  <p>{error}</p>
                  <button type="button" onClick={() => void ask(messages)}>
                    Повторить
                  </button>
                </div>
              )}
              <div ref={end} />
            </div>
          )}
          <form className="shop-lucy-composer" onSubmit={submit}>
            <div>
              <textarea
                ref={input}
                value={text}
                onChange={(event) => setText(event.target.value)}
                aria-label="Сообщение Люсе"
                placeholder="Написать вопрос"
                rows={2}
                maxLength={2000}
                onKeyDown={(event) => {
                  if (
                    event.key === "Enter" &&
                    !event.shiftKey &&
                    !event.nativeEvent.isComposing
                  ) {
                    event.preventDefault();
                    send(text);
                  }
                }}
              />
              <button
                type="submit"
                aria-label="Отправить сообщение Люсе"
                disabled={!text.trim() || pending}
              >
                <ArrowUp size={21} aria-hidden="true" />
              </button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
