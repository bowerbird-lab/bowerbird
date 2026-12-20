import { ToggleGroup as ToggleGroupPrimitive } from "@base-ui/react/toggle-group"
import { cn } from "@workspace/ui/lib/utils"

export interface ToggleGroupProps<Value extends string = string>
  extends ToggleGroupPrimitive.Props<Value> {}

function ToggleGroup<Value extends string = string>({
  className,
  orientation = "horizontal",
  ...props
}: ToggleGroupProps<Value>) {
  return (
    <ToggleGroupPrimitive
      data-slot="toggle-group"
      orientation={orientation}
      className={cn(
        "inline-flex items-center gap-0.5 rounded-2xl bg-muted p-0.5 data-[orientation=vertical]:flex-col data-[orientation=vertical]:items-stretch",
        className
      )}
      {...props}
    />
  )
}

export { ToggleGroup }
