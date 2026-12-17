"use client";

import {
  Children,
  Fragment,
  isValidElement,
  useState,
  type ReactNode,
  type ComponentProps,
} from "react";
import { Select as Primitive } from "radix-ui";
import { Check, ChevronDown, ChevronUp } from "lucide-react";
import { cn } from "@/lib/utils";
import "./controls.css";

type Option = { value: string; label: ReactNode; disabled?: boolean };
function text(node: ReactNode): string {
  return Children.toArray(node)
    .map((child) =>
      isValidElement<{ children?: ReactNode }>(child)
        ? text(child.props.children)
        : String(child),
    )
    .join("");
}
function optionsOf(children: ReactNode): Option[] {
  return Children.toArray(children).flatMap((child): Option[] => {
    if (!isValidElement<ComponentProps<"option">>(child)) return [];
    if (child.type === Fragment) return optionsOf(child.props.children);
    if (child.type !== "option") return [];
    return [
      {
        value: String(child.props.value ?? text(child.props.children)),
        label: child.props.children,
        disabled: child.props.disabled,
      },
    ];
  });
}
type Props = Omit<
  ComponentProps<"button">,
  "value" | "defaultValue" | "onChange" | "children"
> & {
  value?: string | number;
  defaultValue?: string | number;
  name?: string;
  required?: boolean;
  children: ReactNode;
  onChange?: (event: { target: { value: string } }) => void;
};
const empty = "__market_empty__";

export function SelectField({
  children,
  value,
  defaultValue,
  onChange,
  name,
  required,
  disabled,
  className,
  form,
  ...props
}: Props) {
  const options = optionsOf(children);
  const [internal, setInternal] = useState<string | undefined>(
    defaultValue === undefined ? undefined : String(defaultValue),
  );
  const selected =
    value === undefined ? (internal ?? options[0]?.value ?? "") : String(value);
  const red = className?.includes("shop-select");
  return (
    <Primitive.Root
      name={name}
      form={form}
      required={required}
      disabled={disabled}
      value={selected}
      onValueChange={(next) => {
        const actual = next === empty ? "" : next;
        setInternal(actual);
        onChange?.({ target: { value: actual } });
      }}
    >
      <Primitive.Trigger
        {...props}
        className={cn(className, "market-select-trigger")}
      >
        <Primitive.Value
          className="market-select-value"
          placeholder={
            options.find((option) => option.value === "")?.label ?? "Выберите"
          }
        />
        <Primitive.Icon className="market-select-icon">
          <ChevronDown size={16} />
        </Primitive.Icon>
      </Primitive.Trigger>
      <Primitive.Portal>
        <Primitive.Content
          position="popper"
          sideOffset={5}
          collisionPadding={12}
          className={cn("market-select-content", red && "market-control-red")}
        >
          <Primitive.ScrollUpButton className="market-select-scroll">
            <ChevronUp size={14} />
          </Primitive.ScrollUpButton>
          <Primitive.Viewport>
            {options.map((option) => (
              <Primitive.Item
                key={option.value}
                value={option.value || empty}
                disabled={option.disabled || (required && option.value === "")}
                className="market-select-item"
              >
                <Primitive.ItemText>{option.label}</Primitive.ItemText>
                <Primitive.ItemIndicator>
                  <Check size={15} />
                </Primitive.ItemIndicator>
              </Primitive.Item>
            ))}
          </Primitive.Viewport>
          <Primitive.ScrollDownButton className="market-select-scroll">
            <ChevronDown size={14} />
          </Primitive.ScrollDownButton>
        </Primitive.Content>
      </Primitive.Portal>
    </Primitive.Root>
  );
}
