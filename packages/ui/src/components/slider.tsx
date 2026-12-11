import * as React from "react"
import { Slider as SliderPrimitive } from "@base-ui/react/slider"
import { cn } from "@workspace/ui/lib/utils"

function Slider<Value extends number | readonly number[] = number>(
  props: SliderPrimitive.Root.Props<Value>
) {
  return <SliderPrimitive.Root {...props} />
}

function SliderLabel({
  className,
  ...props
}: React.ComponentProps<typeof SliderPrimitive.Label>) {
  return (
    <SliderPrimitive.Label
      data-slot="slider-label"
      className={cn("text-sm font-medium", className)}
      {...props}
    />
  )
}

function SliderValue({
  className,
  ...props
}: React.ComponentProps<typeof SliderPrimitive.Value>) {
  return (
    <SliderPrimitive.Value
      data-slot="slider-value"
      className={cn(
        "text-xs tabular-nums text-muted-foreground",
        className
      )}
      {...props}
    />
  )
}

function SliderControl({
  className,
  ...props
}: React.ComponentProps<typeof SliderPrimitive.Control>) {
  return (
    <SliderPrimitive.Control
      data-slot="slider-control"
      className={cn(
        "relative flex w-full touch-none items-center py-1.5 select-none",
        className
      )}
      {...props}
    />
  )
}

function SliderTrack({
  className,
  ...props
}: React.ComponentProps<typeof SliderPrimitive.Track>) {
  return (
    <SliderPrimitive.Track
      data-slot="slider-track"
      className={cn(
        "relative h-1.5 w-full overflow-hidden rounded-full bg-input",
        className
      )}
      {...props}
    />
  )
}

function SliderIndicator({
  className,
  ...props
}: React.ComponentProps<typeof SliderPrimitive.Indicator>) {
  return (
    <SliderPrimitive.Indicator
      data-slot="slider-indicator"
      className={cn("absolute h-full bg-primary", className)}
      {...props}
    />
  )
}

function SliderThumb({
  className,
  ...props
}: React.ComponentProps<typeof SliderPrimitive.Thumb>) {
  return (
    <SliderPrimitive.Thumb
      data-slot="slider-thumb"
      className={cn(
        "block size-4 rounded-full border-2 border-primary bg-background shadow-sm transition-shadow outline-none select-none focus-visible:ring-3 focus-visible:ring-ring/30 data-[dragging]:ring-3 data-[dragging]:ring-ring/30 disabled:pointer-events-none disabled:opacity-50",
        className
      )}
      {...props}
    />
  )
}

interface SliderFieldProps
  extends Omit<SliderPrimitive.Root.Props<number>, "children"> {
  label?: React.ReactNode
  showValue?: boolean
  valueSuffix?: string
}

/**
 * A single-thumb slider laid out with its label and current value — the shape
 * most settings rows need (contrast, rounding, zoom, threshold).
 */
function SliderField({
  className,
  label,
  showValue = true,
  valueSuffix,
  ...props
}: SliderFieldProps) {
  return (
    <SliderPrimitive.Root
      data-slot="slider-field"
      className={cn("flex w-full flex-col gap-2", className)}
      {...props}
    >
      {label || showValue ? (
        <div className="flex items-center justify-between gap-3">
          {label ? <SliderPrimitive.Label className="text-sm font-medium">{label}</SliderPrimitive.Label> : <span />}
          {showValue ? (
            <SliderPrimitive.Value className="text-xs tabular-nums text-muted-foreground">
              {(formattedValues: readonly string[]) =>
                `${formattedValues[0] ?? ""}${valueSuffix ?? ""}`
              }
            </SliderPrimitive.Value>
          ) : null}
        </div>
      ) : null}
      <SliderPrimitive.Control className="relative flex w-full touch-none items-center py-1.5 select-none">
        <SliderPrimitive.Track className="relative h-1.5 w-full overflow-hidden rounded-full bg-input">
          <SliderPrimitive.Indicator className="absolute h-full bg-primary" />
        </SliderPrimitive.Track>
        <SliderPrimitive.Thumb className="block size-4 rounded-full border-2 border-primary bg-background shadow-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/30 data-[dragging]:ring-3 data-[dragging]:ring-ring/30" />
      </SliderPrimitive.Control>
    </SliderPrimitive.Root>
  )
}

export {
  Slider,
  SliderLabel,
  SliderValue,
  SliderControl,
  SliderTrack,
  SliderIndicator,
  SliderThumb,
  SliderField,
}
