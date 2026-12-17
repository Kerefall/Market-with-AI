"use client";

import type { ComponentProps, ReactNode } from "react";
import { Dialog, DropdownMenu } from "radix-ui";
import { ImageIcon, MoreHorizontal, Search, X } from "lucide-react";
import Image from "next/image";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";

export function PageHeader({
  eyebrow,
  title,
  description,
  children,
}: {
  eyebrow: string;
  title: string;
  description?: string;
  children?: ReactNode;
}) {
  return (
    <header className="seller-page-header">
      <div>
        <p className="seller-eyebrow">{eyebrow}</p>
        <h1>{title}</h1>
        {description && <p className="seller-description">{description}</p>}
      </div>
      {children && <div className="flex flex-wrap gap-3">{children}</div>}
    </header>
  );
}

export function Panel({
  title,
  tools,
  children,
  className = "",
}: {
  title?: string;
  tools?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  return (
    <section className={"seller-panel " + className}>
      {(title || tools) && (
        <div className="seller-panel-header">
          {title && <h2 className="seller-panel-title">{title}</h2>}
          {tools}
        </div>
      )}
      {children}
    </section>
  );
}

export function Badge({
  children,
  tone = "gray",
}: {
  children: ReactNode;
  tone?: "green" | "orange" | "gray" | "purple" | "yellow";
}) {
  return (
    <span className={"seller-badge seller-badge-" + tone}>{children}</span>
  );
}

export function SearchInput(props: ComponentProps<typeof Input>) {
  return (
    <label className="seller-search">
      <Search size={16} aria-hidden="true" />
      <Input type="search" placeholder="Поиск" aria-label="Поиск" {...props} />
    </label>
  );
}

export function ProductThumbnail({
  photo,
  name,
}: {
  photo: string;
  name: string;
}) {
  return (
    <span className="seller-thumb">
      {photo ? (
        <Image src={photo} alt={name} width={32} height={32} unoptimized />
      ) : (
        <ImageIcon size={16} aria-hidden="true" />
      )}
    </span>
  );
}

export function RowMenu({
  label,
  children,
}: {
  label: string;
  children: ReactNode;
}) {
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild>
        <Button
          variant="outline"
          size="icon-sm"
          aria-label={label}
          className="text-primary"
        >
          <MoreHorizontal size={16} />
        </Button>
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          sideOffset={5}
          align="end"
          className="seller-menu"
        >
          {children}
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  );
}

export function FormDialog({
  open,
  onOpenChange,
  title,
  description,
  children,
  className = "",
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  children: ReactNode;
  className?: string;
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="seller-dialog-overlay" />
        <Dialog.Content className={"seller-dialog seller-app " + className}>
          <Dialog.Title>{title}</Dialog.Title>
          <Dialog.Description className="seller-muted mt-1">
            {description}
          </Dialog.Description>
          <Dialog.Close asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label="Закрыть"
              className="absolute top-3 right-3"
            >
              <X size={16} />
            </Button>
          </Dialog.Close>
          {children}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
