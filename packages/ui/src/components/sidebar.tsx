import * as React from "react"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "@workspace/ui/lib/utils"

type SidebarContextValue = {
  collapsed: boolean
  setCollapsed: (collapsed: boolean) => void
  toggleCollapsed: () => void
}

const SidebarContext = React.createContext<SidebarContextValue | null>(null)

function useSidebar(): SidebarContextValue {
  const context = React.useContext(SidebarContext)
  if (!context) {
    throw new Error("useSidebar must be used inside <Sidebar>")
  }
  return context
}

export interface SidebarProps extends React.ComponentProps<"aside"> {
  collapsed?: boolean
  defaultCollapsed?: boolean
  onCollapsedChange?: (collapsed: boolean) => void
  /** Expanded width. Numbers are pixels. */
  width?: string | number
  /** Width while collapsed; icons and counts stay visible. */
  collapsedWidth?: string | number
}

/**
 * Library navigation rail. The collapsed state is exposed both through
 * context (for `SidebarTrigger`) and a `data-collapsed` attribute, so children
 * can use `group-data-[collapsed=true]/sidebar:` without prop drilling.
 */
function Sidebar({
  className,
  children,
  collapsed: controlledCollapsed,
  defaultCollapsed = false,
  onCollapsedChange,
  width = 240,
  collapsedWidth = 56,
  style,
  ...props
}: SidebarProps) {
  const [uncontrolledCollapsed, setUncontrolledCollapsed] =
    React.useState(defaultCollapsed)
  const collapsed = controlledCollapsed ?? uncontrolledCollapsed

  const setCollapsed = React.useCallback(
    (next: boolean) => {
      if (controlledCollapsed === undefined) {
        setUncontrolledCollapsed(next)
      }
      onCollapsedChange?.(next)
    },
    [controlledCollapsed, onCollapsedChange]
  )

  const contextValue = React.useMemo<SidebarContextValue>(
    () => ({
      collapsed,
      setCollapsed,
      toggleCollapsed: () => setCollapsed(!collapsed),
    }),
    [collapsed, setCollapsed]
  )

  return (
    <SidebarContext.Provider value={contextValue}>
      <aside
        data-slot="sidebar"
        data-collapsed={collapsed ? "true" : "false"}
        className={cn(
          "group/sidebar flex h-full shrink-0 flex-col overflow-hidden border-r border-sidebar-border bg-sidebar text-sidebar-foreground transition-[width] duration-200 ease-out",
          className
        )}
        style={{
          width: collapsed ? collapsedWidth : width,
          ...style,
        }}
        {...props}
      >
        {children}
      </aside>
    </SidebarContext.Provider>
  )
}

function SidebarHeader({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="sidebar-header"
      className={cn(
        "flex shrink-0 items-center gap-2 px-2 py-2",
        className
      )}
      {...props}
    />
  )
}

function SidebarContent({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="sidebar-content"
      className={cn(
        "no-scrollbar flex min-h-0 flex-1 flex-col gap-1 overflow-x-hidden overflow-y-auto px-2 py-1",
        className
      )}
      {...props}
    />
  )
}

function SidebarFooter({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="sidebar-footer"
      className={cn(
        "flex shrink-0 items-center gap-2 border-t border-sidebar-border px-2 py-2",
        className
      )}
      {...props}
    />
  )
}

function SidebarGroup({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="sidebar-group"
      className={cn("flex w-full flex-col gap-0.5 py-1", className)}
      {...props}
    />
  )
}

function SidebarGroupLabel({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="sidebar-group-label"
      className={cn(
        "truncate px-2 py-1 text-[11px] font-medium tracking-wider text-muted-foreground uppercase group-data-[collapsed=true]/sidebar:hidden",
        className
      )}
      {...props}
    />
  )
}

function SidebarGroupContent({
  className,
  ...props
}: React.ComponentProps<"ul">) {
  return (
    <ul
      data-slot="sidebar-group-content"
      className={cn("flex w-full min-w-0 flex-col gap-0.5", className)}
      {...props}
    />
  )
}

function SidebarMenuItem({ className, ...props }: React.ComponentProps<"li">) {
  return (
    <li
      data-slot="sidebar-menu-item"
      className={cn("relative w-full", className)}
      {...props}
    />
  )
}

export interface SidebarMenuButtonProps
  extends React.ComponentProps<"button"> {
  active?: boolean
  icon?: React.ReactNode
  label?: React.ReactNode
  badge?: React.ReactNode
  badgeVariant?: "count" | "none"
}

function SidebarMenuButton({
  className,
  active,
  icon,
  label,
  badge,
  badgeVariant = "count",
  children,
  type = "button",
  ...props
}: SidebarMenuButtonProps) {
  const hasBadge = badge !== undefined && badge !== null && badge !== ""
  return (
    <button
      type={type}
      data-slot="sidebar-menu-button"
      data-active={active ? "true" : undefined}
      title={typeof label === "string" ? label : undefined}
      className={cn(
        "flex h-8 w-full min-w-0 items-center gap-2 rounded-xl px-2 text-left text-sm text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-3 focus-visible:ring-sidebar-ring/40 disabled:pointer-events-none disabled:opacity-50 data-[active=true]:bg-sidebar-accent data-[active=true]:font-medium data-[active=true]:text-sidebar-accent-foreground [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
        className
      )}
      {...props}
    >
      {children ?? (
        <>
          {icon ? (
            <span className="flex size-4 shrink-0 items-center justify-center [&_svg:not([class*='size-'])]:size-4">
              {icon}
            </span>
          ) : null}
          {label ? (
            <span className="min-w-0 flex-1 truncate group-data-[collapsed=true]/sidebar:hidden">
              {label}
            </span>
          ) : null}
          {hasBadge ? (
            <SidebarMenuBadge variant={badgeVariant}>
              {badge}
            </SidebarMenuBadge>
          ) : null}
        </>
      )}
    </button>
  )
}

const sidebarMenuBadgeVariants = cva("ml-auto shrink-0", {
  variants: {
    variant: {
      count:
        "inline-flex h-4 min-w-4 items-center justify-center rounded-full bg-muted px-1 text-[10px] leading-none font-medium tabular-nums text-muted-foreground group-data-[collapsed=true]/sidebar:hidden",
      none: "size-1.5 rounded-full bg-muted-foreground group-data-[collapsed=true]/sidebar:absolute group-data-[collapsed=true]/sidebar:top-1.5 group-data-[collapsed=true]/sidebar:right-1.5 group-data-[collapsed=true]/sidebar:ml-0",
    },
  },
  defaultVariants: {
    variant: "count",
  },
})

export interface SidebarMenuBadgeProps
  extends React.ComponentProps<"span">,
    VariantProps<typeof sidebarMenuBadgeVariants> {}

function SidebarMenuBadge({
  className,
  variant = "count",
  ...props
}: SidebarMenuBadgeProps) {
  return (
    <span
      data-slot="sidebar-menu-badge"
      data-variant={variant}
      className={cn(sidebarMenuBadgeVariants({ variant }), className)}
      {...props}
    />
  )
}

function SidebarSeparator({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="sidebar-separator"
      role="separator"
      className={cn("mx-2 my-1 h-px shrink-0 bg-sidebar-border", className)}
      {...props}
    />
  )
}

function SidebarTrigger({
  className,
  onClick,
  ...props
}: React.ComponentProps<"button">) {
  const { collapsed, toggleCollapsed } = useSidebar()
  return (
    <button
      type="button"
      data-slot="sidebar-trigger"
      aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
      aria-expanded={!collapsed}
      className={cn(
        "inline-flex size-7 shrink-0 items-center justify-center rounded-lg text-muted-foreground transition-colors outline-none hover:bg-sidebar-accent hover:text-sidebar-accent-foreground focus-visible:ring-3 focus-visible:ring-sidebar-ring/40",
        className
      )}
      {...props}
      onClick={(event) => {
        onClick?.(event)
        if (!event.defaultPrevented) {
          toggleCollapsed()
        }
      }}
    >
      <PanelLeftIcon
        className={cn(
          "size-4 transition-transform duration-200",
          collapsed && "rotate-180"
        )}
      />
    </button>
  )
}

function SidebarInset({ className, ...props }: React.ComponentProps<"main">) {
  return (
    <main
      data-slot="sidebar-inset"
      className={cn("flex min-w-0 flex-1 flex-col", className)}
      {...props}
    />
  )
}

function PanelLeftIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 16 16"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      className={className}
    >
      <rect x="2.25" y="2.75" width="11.5" height="10.5" rx="2" />
      <path d="M6.25 2.75v10.5" />
    </svg>
  )
}

export {
  Sidebar,
  SidebarHeader,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupLabel,
  SidebarGroupContent,
  SidebarMenuItem,
  SidebarMenuButton,
  SidebarMenuBadge,
  SidebarSeparator,
  SidebarTrigger,
  SidebarInset,
  useSidebar,
  sidebarMenuBadgeVariants,
}
