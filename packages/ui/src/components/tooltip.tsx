import * as React from "react"
import { Tooltip as TooltipPrimitive } from "@base-ui/react/tooltip"
import { cn } from "@workspace/ui/lib/utils"

const TooltipProvider = TooltipPrimitive.Provider
const Tooltip = TooltipPrimitive.Root
const TooltipTrigger = TooltipPrimitive.Trigger
const TooltipPortal = TooltipPrimitive.Portal

type TooltipPositionerProps = React.ComponentProps<
  typeof TooltipPrimitive.Positioner
>

export interface TooltipContentProps
  extends React.ComponentProps<typeof TooltipPrimitive.Popup> {
  align?: TooltipPositionerProps["align"]
  side?: TooltipPositionerProps["side"]
  sideOffset?: TooltipPositionerProps["sideOffset"]
}

function TooltipContent({
  className,
  align = "center",
  side = "top",
  sideOffset = 6,
  ...props
}: TooltipContentProps) {
  return (
    <TooltipPrimitive.Portal>
      <TooltipPrimitive.Positioner
        data-slot="tooltip-positioner"
        align={align}
        side={side}
        sideOffset={sideOffset}
        className="z-50 outline-none"
      >
        <TooltipPrimitive.Popup
          data-slot="tooltip-content"
          className={cn(
            "w-fit max-w-64 rounded-lg bg-primary px-2 py-1 text-xs leading-relaxed text-primary-foreground shadow-md duration-100 data-[starting-style]:scale-95 data-[starting-style]:opacity-0 data-[ending-style]:scale-95 data-[ending-style]:opacity-0",
            className
          )}
          {...props}
        />
      </TooltipPrimitive.Positioner>
    </TooltipPrimitive.Portal>
  )
}

/**
 * Convenience pair for the common "icon button with a label" case.
 */
function TooltipButton({
  label,
  children,
  side,
  align,
  className,
  contentClassName,
  ...props
}: React.ComponentProps<typeof TooltipPrimitive.Trigger> & {
  label: React.ReactNode
  side?: TooltipContentProps["side"]
  align?: TooltipContentProps["align"]
  contentClassName?: string
}) {
  return (
    <Tooltip>
      <TooltipTrigger className={className} {...props}>
        {children}
      </TooltipTrigger>
      <TooltipContent side={side} align={align} className={contentClassName}>
        {label}
      </TooltipContent>
    </Tooltip>
  )
}

export {
  Tooltip,
  TooltipProvider,
  TooltipTrigger,
  TooltipPortal,
  TooltipContent,
  TooltipButton,
}
