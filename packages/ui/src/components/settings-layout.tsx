import * as React from "react"
import { cn } from "@workspace/ui/lib/utils"
import {
  Field,
  FieldContent,
  FieldControl,
  FieldDescription,
  FieldLabel,
} from "@workspace/ui/components/field"

/**
 * Settings window shell: a fixed group rail on the left, a scrolling page on
 * the right. Mirrors Pond's `sidebar / page / sections / field-control` split
 * with the four top-level groups supplied by the caller.
 */
function SettingsLayout({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="settings-layout"
      className={cn(
        "grid h-full min-h-0 grid-cols-1 overflow-hidden bg-background md:grid-cols-[220px_minmax(0,1fr)]",
        className
      )}
      {...props}
    />
  )
}

function SettingsNav({ className, ...props }: React.ComponentProps<"aside">) {
  return (
    <aside
      data-slot="settings-nav"
      className={cn(
        "no-scrollbar flex h-full min-h-0 flex-col gap-1 overflow-y-auto border-b border-border bg-sidebar/50 p-2 md:border-r md:border-b-0",
        className
      )}
      {...props}
    />
  )
}

function SettingsNavHeader({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="settings-nav-header"
      className={cn("flex flex-col gap-0.5 px-2 py-2", className)}
      {...props}
    />
  )
}

function SettingsNavGroup({
  label,
  className,
  children,
  ...props
}: React.ComponentProps<"div"> & { label?: React.ReactNode }) {
  return (
    <div
      data-slot="settings-nav-group"
      className={cn("flex flex-col gap-0.5 py-1", className)}
      {...props}
    >
      {label ? (
        <div className="truncate px-2 py-1 text-[11px] font-medium tracking-wider text-muted-foreground uppercase">
          {label}
        </div>
      ) : null}
      {children}
    </div>
  )
}

export interface SettingsNavItemProps
  extends Omit<React.ComponentProps<"button">, "children"> {
  label: React.ReactNode
  icon?: React.ReactNode
  active?: boolean
  badge?: React.ReactNode
}

function SettingsNavItem({
  className,
  label,
  icon,
  active,
  badge,
  type = "button",
  ...props
}: SettingsNavItemProps) {
  return (
    <button
      type={type}
      data-slot="settings-nav-item"
      data-active={active ? "true" : undefined}
      className={cn(
        "flex h-8 w-full items-center gap-2 rounded-xl px-2 text-left text-sm text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-3 focus-visible:ring-sidebar-ring/40 disabled:pointer-events-none disabled:opacity-50 data-[active=true]:bg-sidebar-accent data-[active=true]:font-medium data-[active=true]:text-sidebar-accent-foreground [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
        className
      )}
      {...props}
    >
      {icon ? (
        <span className="flex size-4 shrink-0 items-center justify-center">
          {icon}
        </span>
      ) : null}
      <span className="min-w-0 flex-1 truncate">{label}</span>
      {badge !== undefined && badge !== null ? (
        <span className="shrink-0 text-[10px] font-medium tabular-nums text-muted-foreground">
          {badge}
        </span>
      ) : null}
    </button>
  )
}

function SettingsNavFooter({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="settings-nav-footer"
      className={cn("mt-auto flex flex-col gap-1 px-1 pt-2", className)}
      {...props}
    />
  )
}

function SettingsContent({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="settings-content"
      className={cn(
        "no-scrollbar h-full min-h-0 overflow-y-auto overflow-x-hidden",
        className
      )}
      {...props}
    />
  )
}

export interface SettingsPageProps
  extends Omit<React.ComponentProps<"div">, "title"> {
  title: React.ReactNode
  description?: React.ReactNode
  eyebrow?: React.ReactNode
  actions?: React.ReactNode
}

function SettingsPage({
  className,
  title,
  description,
  eyebrow,
  actions,
  children,
  ...props
}: SettingsPageProps) {
  return (
    <div
      data-slot="settings-page"
      className={cn(
        "mx-auto flex w-full max-w-2xl flex-col gap-6 px-6 py-6",
        className
      )}
      {...props}
    >
      <header className="flex flex-col gap-1.5">
        {eyebrow ? (
          <div className="text-[11px] font-medium tracking-wider text-muted-foreground uppercase">
            {eyebrow}
          </div>
        ) : null}
        <div className="flex items-start justify-between gap-3">
          <div className="flex min-w-0 flex-col gap-1">
            <h1 className="font-heading text-lg font-semibold tracking-tight">
              {title}
            </h1>
            {description ? (
              <p className="text-sm leading-relaxed text-muted-foreground">
                {description}
              </p>
            ) : null}
          </div>
          {actions ? (
            <div className="flex shrink-0 items-center gap-2">{actions}</div>
          ) : null}
        </div>
      </header>
      <div className="flex flex-col gap-6">{children}</div>
    </div>
  )
}

export interface SettingsSectionProps
  extends Omit<React.ComponentProps<"section">, "title"> {
  title?: React.ReactNode
  description?: React.ReactNode
  actions?: React.ReactNode
}

function SettingsSection({
  className,
  title,
  description,
  actions,
  children,
  ...props
}: SettingsSectionProps) {
  return (
    <section
      data-slot="settings-section"
      className={cn(
        "flex flex-col gap-4 rounded-[min(var(--radius-4xl),24px)] border border-border bg-card p-4 text-card-foreground shadow-xs",
        className
      )}
      {...props}
    >
      {title || description || actions ? (
        <header className="flex items-start justify-between gap-3">
          <div className="flex min-w-0 flex-col gap-1">
            {title ? (
              <h2 className="text-sm font-medium">{title}</h2>
            ) : null}
            {description ? (
              <p className="text-xs leading-relaxed text-muted-foreground">
                {description}
              </p>
            ) : null}
          </div>
          {actions ? (
            <div className="flex shrink-0 items-center gap-2">{actions}</div>
          ) : null}
        </header>
      ) : null}
      {children}
    </section>
  )
}

function SettingsGroup({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="settings-group"
      className={cn(
        "@container/field-group flex w-full flex-col divide-y divide-border",
        className
      )}
      {...props}
    />
  )
}

export interface SettingsRowProps
  extends Omit<React.ComponentProps<typeof Field>, "children"> {
  label: React.ReactNode
  description?: React.ReactNode
  htmlFor?: string
  children?: React.ReactNode
}

/** A label + help text row with its control on the right. */
function SettingsRow({
  className,
  label,
  description,
  htmlFor,
  children,
  ...props
}: SettingsRowProps) {
  return (
    <Field
      data-slot="settings-row"
      orientation="horizontal"
      className={cn("py-3 first:pt-0 last:pb-0", className)}
      {...props}
    >
      <FieldContent>
        <FieldLabel htmlFor={htmlFor}>{label}</FieldLabel>
        {description ? (
          <FieldDescription>{description}</FieldDescription>
        ) : null}
      </FieldContent>
      <FieldControl>{children}</FieldControl>
    </Field>
  )
}

export {
  SettingsLayout,
  SettingsNav,
  SettingsNavHeader,
  SettingsNavGroup,
  SettingsNavItem,
  SettingsNavFooter,
  SettingsContent,
  SettingsPage,
  SettingsSection,
  SettingsGroup,
  SettingsRow,
}
