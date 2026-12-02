import type { HTMLAttributes, ReactNode } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  buttonVariants,
  cn,
} from "@luixtech/ui";

export interface SubSidebarItem {
  href: string;
  title: string;
  icon: ReactNode;
}

interface SubSidebarProps extends HTMLAttributes<HTMLElement> {
  items: SubSidebarItem[];
}

export function SubSidebar({ className, items, ...props }: SubSidebarProps) {
  const { pathname } = useLocation();
  const navigate = useNavigate();

  const currentHref =
    items.find((item) => item.href === pathname)?.href ?? items[0]?.href ?? "";

  return (
    <>
      <div className="p-1 md:hidden">
        <Select value={currentHref} onValueChange={(val) => navigate(val)}>
          <SelectTrigger className="h-11 w-full rounded-xl">
            <SelectValue placeholder="Select Section" />
          </SelectTrigger>
          <SelectContent>
            {items.map((item) => (
              <SelectItem key={item.href} value={item.href}>
                <div className="flex items-center gap-3 py-0.5">
                  <span>{item.icon}</span>
                  <span className="text-sm font-medium">{item.title}</span>
                </div>
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div className="hidden w-full overflow-x-auto bg-background px-1 py-2 md:block">
        <nav
          className={cn(
            "flex space-x-2 lg:flex-col lg:space-x-0 lg:space-y-1",
            className,
          )}
          {...props}
        >
          {items.map((item) => {
            const isActive =
              pathname === item.href ||
              (item.href === "/account" && pathname === "/account/settings");
            return (
              <Link
                key={item.href}
                to={item.href}
                className={cn(
                  buttonVariants({ variant: "ghost" }),
                  isActive
                    ? "bg-muted hover:bg-muted font-semibold"
                    : "hover:bg-transparent hover:underline text-muted-foreground hover:text-foreground",
                  "justify-start",
                )}
              >
                <span className="mr-2">{item.icon}</span>
                {item.title}
              </Link>
            );
          })}
        </nav>
      </div>
    </>
  );
}
