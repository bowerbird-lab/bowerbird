import * as React from "react"
import { cn } from "@workspace/ui/lib/utils"
import { Label } from "@workspace/ui/components/label"

type FieldOrientation = "vertical" | "horizontal" | "responsive"

export interface FieldProps extends React.ComponentProps<"div"> {
  /** `horizontal` is the switch-row shape; `vertical` is a stacked form row. */
  orientation?: FieldOrientation
  invalid?: boolean
  disabled?: boolean
}

/**
 * One settings row. Keep the control inside `FieldControl`; labels and help
 * text go in `FieldLabel` / `FieldDescription` so both layouts stay aligned.
 */
function Field({
  className,
  orientation = "vertical",
  invalid,
  disabled,
  ...props
}: FieldProps) {
  return (
    <div
      data-slot="field"
      data-orientation={orientation}
      data-invalid={invalid ? "" : undefined}
      data-disabled={disabled ? "" : undefined}
      className={cn(
        "group/field flex w-full gap-2.5 data-[orientation=horizontal]:flex-row data-[orientation=horizontal]:items-center data-[orientation=horizontal]:justify-between data-[orientation=responsive]:flex-col data-[orientation=responsive]:@md/field-group:flex-row data-[orientation=responsive]:@md/field-group:items-center data-[orientation=vertical]:flex-col data-[disabled]:opacity-60",
        className
      )}
      {...props}
    />
  )
}

function FieldContent({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="field-content"
      className={cn(
        "flex min-w-0 flex-col gap-1 group-data-[orientation=horizontal]/field:flex-1",
        className
      )}
      {...props}
    />
  )
}

export interface FieldLabelProps
  extends React.ComponentProps<typeof Label> {
  optional?: boolean
}

function FieldLabel({
  className,
  children,
  optional,
  ...props
}: FieldLabelProps) {
  return (
    <Label
      data-slot="field-label"
      className={cn(
        "w-fit gap-1.5 text-sm font-medium group-data-[disabled]/field:pointer-events-none",
        className
      )}
      {...props}
    >
      {children}
      {optional ? (
        <span className="text-xs font-normal text-muted-foreground">
          Optional
        </span>
      ) : null}
    </Label>
  )
}

function FieldDescription({
  className,
  ...props
}: React.ComponentProps<"p">) {
  return (
    <p
      data-slot="field-description"
      className={cn(
        "text-xs leading-relaxed text-muted-foreground group-data-[invalid]/field:text-destructive",
        className
      )}
      {...props}
    />
  )
}

function FieldControl({
  className,
  ...props
}: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="field-control"
      className={cn(
        "flex min-w-0 items-center group-data-[orientation=horizontal]/field:shrink-0 group-data-[orientation=horizontal]/field:justify-end",
        className
      )}
      {...props}
    />
  )
}

export interface FieldErrorProps extends React.ComponentProps<"p"> {
  /** Renders nothing when there is no message, so rows stay compact. */
  children?: React.ReactNode
}

function FieldError({ className, children, ...props }: FieldErrorProps) {
  if (!children) {
    return null
  }
  return (
    <p
      data-slot="field-error"
      role="alert"
      className={cn("text-xs font-medium text-destructive", className)}
      {...props}
    >
      {children}
    </p>
  )
}

function FieldGroup({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="field-group"
      className={cn(
        "@container/field-group flex w-full flex-col gap-5",
        className
      )}
      {...props}
    />
  )
}

function FieldSet({ className, ...props }: React.ComponentProps<"fieldset">) {
  return (
    <fieldset
      data-slot="field-set"
      className={cn("flex w-full flex-col gap-4", className)}
      {...props}
    />
  )
}

function FieldLegend({
  className,
  variant = "legend",
  ...props
}: React.ComponentProps<"legend"> & {
  variant?: "legend" | "label"
}) {
  return (
    <legend
      data-slot="field-legend"
      data-variant={variant}
      className={cn(
        "mb-2 font-medium data-[variant=label]:text-sm data-[variant=legend]:text-base",
        className
      )}
      {...props}
    />
  )
}

export {
  Field,
  FieldContent,
  FieldLabel,
  FieldDescription,
  FieldControl,
  FieldError,
  FieldGroup,
  FieldSet,
  FieldLegend,
}
