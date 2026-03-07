import type { ReactNode } from "react";
import { cn } from "../lib/utils";

const variantClasses: Record<string, string> = {
  green: "bg-green-100 text-green-800",
  red: "bg-red-100 text-red-800",
  yellow: "bg-yellow-100 text-yellow-800",
  blue: "bg-blue-100 text-blue-800",
  gray: "bg-gray-100 text-gray-700",
  teal: "bg-teal-100 text-teal-800",
};

export function Badge({
  children,
  variant = "gray",
  className,
}: {
  children: ReactNode;
  variant?: keyof typeof variantClasses;
  className?: string;
}) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-medium",
        variantClasses[variant] ?? variantClasses.gray,
        className,
      )}
    >
      {children}
    </span>
  );
}
