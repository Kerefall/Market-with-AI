"use client";

import {
  useId,
  useRef,
  useState,
  type ComponentProps,
  type KeyboardEvent,
} from "react";
import { Popover } from "radix-ui";
import { CalendarDays, ChevronLeft, ChevronRight } from "lucide-react";
import { cn } from "@/lib/utils";
import "./controls.css";

type Props = Omit<
  ComponentProps<"input">,
  "type" | "value" | "defaultValue" | "onChange"
> & {
  type?: "date" | "datetime-local";
  value?: string;
  defaultValue?: string;
  onChange?: (event: { target: { value: string } }) => void;
};
const iso = (date: Date) =>
  `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, "0")}-${String(date.getDate()).padStart(2, "0")}`;

export function DatePicker({
  type = "date",
  value,
  defaultValue = "",
  onChange,
  className,
  name,
  required,
  disabled,
  id,
  ...props
}: Props) {
  const calendarId = useId();
  const [internal, setInternal] = useState(defaultValue);
  const current = value ?? internal;
  const initial = current
    ? new Date(current.slice(0, 10) + "T12:00:00")
    : new Date();
  const [month, setMonth] = useState(initial);
  const [focused, setFocused] = useState(iso(initial));
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const calendar = useRef<HTMLTableElement>(null);
  const timed = type === "datetime-local";
  const time = current.split("T")[1] ?? "00:00";
  function update(next: string) {
    setInternal(next);
    onChange?.({ target: { value: next } });
  }
  function choose(date: Date) {
    const day = iso(date);
    setFocused(day);
    update(day + (timed ? "T" + time : ""));
    if (!timed) setOpen(false);
  }
  function move(event: KeyboardEvent, day: Date) {
    const shifts: Record<string, number> = {
      ArrowLeft: -1,
      ArrowRight: 1,
      ArrowUp: -7,
      ArrowDown: 7,
      Home: -((day.getDay() + 6) % 7),
      End: 6 - ((day.getDay() + 6) % 7),
    };
    if (
      !(event.key in shifts) &&
      event.key !== "PageUp" &&
      event.key !== "PageDown"
    )
      return;
    event.preventDefault();
    const next = new Date(day);
    if (event.key === "PageUp" || event.key === "PageDown") {
      const target = new Date(
        day.getFullYear(),
        day.getMonth() + (event.key === "PageUp" ? -1 : 1),
        1,
      );
      next.setTime(
        new Date(
          target.getFullYear(),
          target.getMonth(),
          Math.min(
            day.getDate(),
            new Date(target.getFullYear(), target.getMonth() + 1, 0).getDate(),
          ),
        ).getTime(),
      );
    } else next.setDate(next.getDate() + shifts[event.key]);
    setMonth(next);
    setFocused(iso(next));
    requestAnimationFrame(() =>
      calendar.current
        ?.querySelector<HTMLButtonElement>(`[data-day="${iso(next)}"]`)
        ?.focus(),
    );
  }
  const first = new Date(month.getFullYear(), month.getMonth(), 1);
  const offset = (first.getDay() + 6) % 7;
  const days = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
  return (
    <span className={cn("market-date-field", className)}>
      <Popover.Root
        open={open}
        onOpenChange={(next) => {
          if (next) {
            setMonth(initial);
            setFocused(iso(initial));
          }
          setOpen(next);
        }}
      >
        <Popover.Trigger asChild>
          <button
            ref={trigger}
            id={id}
            type="button"
            role="combobox"
            aria-controls={calendarId}
            aria-expanded={open}
            className="market-date-trigger"
            disabled={disabled}
            aria-label={props["aria-label"]}
            aria-required={required}
          >
            {current
              ? initial.toLocaleDateString("ru-RU") + (timed ? " " + time : "")
              : "Выберите дату"}
            <CalendarDays size={16} />
          </button>
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Content
            id={calendarId}
            className="market-calendar"
            align="start"
            sideOffset={6}
            collisionPadding={12}
            onOpenAutoFocus={(event) => {
              event.preventDefault();
              calendar.current
                ?.querySelector<HTMLButtonElement>(`[data-day="${focused}"]`)
                ?.focus();
            }}
          >
            <div className="market-calendar-header">
              <button
                type="button"
                aria-label="Предыдущий месяц"
                onClick={() => {
                  const next = new Date(
                    month.getFullYear(),
                    month.getMonth() - 1,
                    1,
                  );
                  setMonth(next);
                  setFocused(iso(next));
                }}
              >
                <ChevronLeft size={16} />
              </button>
              <strong aria-live="polite">
                {month.toLocaleDateString("ru-RU", {
                  month: "long",
                  year: "numeric",
                })}
              </strong>
              <button
                type="button"
                aria-label="Следующий месяц"
                onClick={() => {
                  const next = new Date(
                    month.getFullYear(),
                    month.getMonth() + 1,
                    1,
                  );
                  setMonth(next);
                  setFocused(iso(next));
                }}
              >
                <ChevronRight size={16} />
              </button>
            </div>
            <table ref={calendar} role="grid" aria-label="Календарь">
              <thead>
                <tr>
                  {["Пн", "Вт", "Ср", "Чт", "Пт", "Сб", "Вс"].map((day) => (
                    <th key={day} scope="col">
                      {day}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {Array.from(
                  { length: Math.ceil((offset + days) / 7) },
                  (_, week) => (
                    <tr key={week}>
                      {Array.from({ length: 7 }, (_, index) => {
                        const number = week * 7 + index - offset + 1;
                        const date = new Date(
                          month.getFullYear(),
                          month.getMonth(),
                          number,
                        );
                        const day = iso(date);
                        return (
                          <td key={index}>
                            {number > 0 && number <= days && (
                              <button
                                type="button"
                                data-day={day}
                                tabIndex={focused === day ? 0 : -1}
                                aria-label={date.toLocaleDateString("ru-RU", {
                                  day: "numeric",
                                  month: "long",
                                  year: "numeric",
                                })}
                                aria-pressed={current.slice(0, 10) === day}
                                onKeyDown={(event) => move(event, date)}
                                onClick={() => choose(date)}
                              >
                                {number}
                              </button>
                            )}
                          </td>
                        );
                      })}
                    </tr>
                  ),
                )}
              </tbody>
            </table>
            {timed && (
              <div className="market-calendar-time">
                Время
                {[0, 1].map((part) => (
                  <input
                    key={part}
                    type="number"
                    aria-label={part ? "Минуты" : "Часы"}
                    min={0}
                    max={part ? 59 : 23}
                    value={Number(time.split(":")[part])}
                    onChange={(event) => {
                      const parts = time.split(":");
                      parts[part] = String(
                        Math.max(
                          0,
                          Math.min(part ? 59 : 23, Number(event.target.value)),
                        ),
                      ).padStart(2, "0");
                      update(
                        (current.slice(0, 10) || iso(month)) +
                          "T" +
                          parts.join(":"),
                      );
                    }}
                  />
                ))}
              </div>
            )}
            <div className="market-calendar-footer">
              <button
                type="button"
                onClick={() => {
                  setMonth(new Date());
                  choose(new Date());
                }}
              >
                Сегодня
              </button>
              <button
                type="button"
                onClick={() => {
                  update("");
                  setOpen(false);
                }}
              >
                Очистить
              </button>
              {timed && (
                <button type="button" onClick={() => setOpen(false)}>
                  Готово
                </button>
              )}
            </div>
          </Popover.Content>
        </Popover.Portal>
      </Popover.Root>
      <input
        {...props}
        type="text"
        name={name}
        value={current}
        required={required}
        disabled={disabled}
        tabIndex={-1}
        aria-hidden="true"
        className="sr-only"
        onChange={() => {}}
        onInvalid={(event) => {
          event.preventDefault();
          trigger.current?.focus();
          setOpen(true);
        }}
      />
    </span>
  );
}
