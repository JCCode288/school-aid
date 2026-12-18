import * as React from "react"
import { cn } from "@/lib/utils"

function Input({ className, type, ...props }: React.ComponentProps<"input">) {
  return (
    <input
      type={type}
      data-slot="input"
      className={cn(
        "min-h-[var(--h-control)] w-[var(--input-w)] min-w-0 rounded-control border-2 border-input bg-background px-3 py-1 text-input font-bold text-foreground outline-none transition-[color,box-shadow] selection:bg-primary selection:text-primary-foreground placeholder:font-normal placeholder:text-muted-foreground disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50",
        "focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50",
        "aria-invalid:border-destructive aria-invalid:ring-destructive/20",
        "[[data-layout=office]_&]:border-[1px] [[data-layout=office]_&]:font-normal",
        className
      )}
      {...props}
    />
  )
}

export { Input }
