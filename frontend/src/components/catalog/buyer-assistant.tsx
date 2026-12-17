"use client";

import Image from "next/image";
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

type Message = { id: number; role: "user" | "assistant"; text: string };
const starters = [
  { title: "Что умеет Люся", prompt: "Что ты умеешь?", icon: Sparkles },
  { title: "Подбери подарок", prompt: "Помоги подобрать подарок", icon: Gift },
  {
    title: "Сравни товары",
    prompt: "Помоги сравнить товары",
    icon: ArrowLeftRight,
  },
];

// Временные ответы для демонстрации интерфейса покупателя, без обращения к API продавца.
function mockReply(text: string, previous?: string) {
  const query = text.toLocaleLowerCase("ru-RU");
  if (/умеешь|умеет|помочь|возможности/.test(query))
    return "Помогу сориентироваться в магазине, подобрать подарок и сравнить товары по характеристикам. Расскажите, что ищете и на какую сумму рассчитываете, и начнём вместе.";
  if (/подар/.test(query))
    return "Давайте подберём что-нибудь приятное! Для кого выбираете подарок, по какому поводу и какой бюджет? Можно также рассказать об увлечениях человека.";
  if (/сравн/.test(query))
    return "Напишите названия или отправьте ссылки на два товара из магазина. И расскажите, что для вас важнее: цена, материал, размер или другие характеристики.";
  if (previous && /подар/.test(previous.toLocaleLowerCase("ru-RU")))
    return "Спасибо, теперь понятнее! Что человеку ближе: уютные вещи для дома, товары для сада или практичные подарки? Так будет легче сузить выбор.";
  if (/спасибо|благодар/.test(query))
    return "Пожалуйста! Если захотите уточнить детали или посмотреть другие варианты, я рядом.";
  return "Расскажите чуть подробнее, что вы ищете: для кого покупка, какой бюджет и что особенно важно. Можно прислать название или ссылку на товар, чтобы обсудить его характеристики.";
}

export function BuyerAssistant() {
  const [open, setOpen] = useState(false);
  const [messages, setMessages] = useState<Message[]>([]);
  const [text, setText] = useState("");
  const [pending, setPending] = useState(false);
  const nextId = useRef(0);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const end = useRef<HTMLDivElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);

  useEffect(
    () => () => {
      if (timer.current) clearTimeout(timer.current);
    },
    [],
  );
  useEffect(() => {
    if (open && messages.length)
      end.current?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [open, messages, pending]);

  function send(value: string) {
    const message = value.trim();
    if (!message || pending) return;
    const previous = messages.findLast((item) => item.role === "user")?.text;
    const userId = nextId.current++;
    setMessages((current) => [
      ...current,
      { id: userId, role: "user", text: message },
    ]);
    setText("");
    setPending(true);
    timer.current = setTimeout(() => {
      const assistantId = nextId.current++;
      setMessages((current) => [
        ...current,
        {
          id: assistantId,
          role: "assistant",
          text: mockReply(message, previous),
        },
      ]);
      setPending(false);
      timer.current = null;
    }, 650);
    input.current?.focus();
  }
  function submit(event: FormEvent) {
    event.preventDefault();
    send(text);
  }
  function reset() {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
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
                  src="/images/lucy-robot.png"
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
