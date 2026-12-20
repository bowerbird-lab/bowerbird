import * as React from "react"
import { Radio as RadioPrimitive } from "@base-ui/react/radio"
import { RadioGroup as RadioGroupPrimitive } from "@base-ui/react/radio-group"
import { cn } from "@workspace/ui/lib/utils"

export interface RadioGroupProps
  extends RadioGroupPrimitive.Props<string> {}

function RadioGroup({ className, ...props }: RadioGroupProps) {
  return (
    <RadioGroupPrimitive
      data-slot="radio-group"
      className={cn("grid gap-2.5", className)}
      {...props}
    />
  )
}

export interface RadioGroupItemProps
  extends RadioPrimitive.Root.Props<string> {}

function RadioGroupItem({ className, ...props }: RadioGroupItemProps) {
  return (
    <RadioPrimitive.Root
      data-slot="radio-group-item"
      className={cn(
        "peer flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-full border border-input bg-transparent text-primary transition-[color,box-shadow,border-color] outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/30 disabled:cursor-not-allowed disabled:opacity-50 data-[checked]:border-primary aria-invalid:border-destructive aria-invalid:ring-3 aria-invalid:ring-destructive/20 dark:bg-input/30 dark:aria-invalid:border-destructive/50 dark:aria-invalid:ring-destructive/40",
        className
      )}
      {...props}
    >
      <RadioPrimitive.Indicator
        data-slot="radio-group-indicator"
        className="size-2 rounded-full bg-primary data-[starting-style]:scale-75 data-[starting-style]:opacity-0 data-[ending-style]:scale-75 data-[ending-style]:opacity-0"
      />
    </RadioPrimitive.Root>
  )
}

interface RadioGroupOptionProps extends Omit<RadioGroupItemProps, "value"> {
  value: string
  label: React.ReactNode
  description?: React.ReactNode
  className?: string
}

function RadioGroupOption({
  value,
  label,
  description,
  className,
  id,
  ...props
}: RadioGroupOptionProps) {
  const generatedId = React.useId()
  const optionId = id ?? generatedId
  return (
    <label
      data-slot="radio-group-option"
      htmlFor={optionId}
      className={cn(
        "flex cursor-pointer items-start gap-2.5 rounded-xl px-1 py-0.5 text-sm has-data-[disabled]:cursor-not-allowed has-data-[disabled]:opacity-50",
        className
      )}
    >
      <RadioGroupItem id={optionId} value={value} className="mt-0.5" {...props} />
      <span className="flex flex-col gap-0.5">
        <span className="leading-none font-medium">{label}</span>
        {description ? (
          <span className="text-xs text-muted-foreground">{description}</span>
        ) : null}
      </span>
    </label>
  )
}

export { RadioGroup, RadioGroupItem, RadioGroupOption }
