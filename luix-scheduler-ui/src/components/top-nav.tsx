import { Link, useLocation } from "react-router-dom";
import { cn } from "@luixtech/ui";

export interface TopNavLink {
  title: string;
  href: string;
}

interface TopNavProps extends React.HTMLAttributes<HTMLElement> {
  links: TopNavLink[];
}

function isNavActive(pathname: string, href: string) {
  if (href === "/") return pathname === "/";
  return pathname === href || pathname.startsWith(`${href}/`);
}

export function TopNav({ className, links, ...props }: TopNavProps) {
  const location = useLocation();

  return (
    <nav
      className={cn("hidden h-11 items-center md:flex", className)}
      {...props}
    >
      {links.map(({ title, href }, index) => {
        const isActive = isNavActive(location.pathname, href);
        return (
          <div key={`${title}-${href}`} className="flex h-full items-center">
            {index > 0 && (
              <span
                className="mx-3.5 h-3 w-px bg-border lg:mx-4"
                aria-hidden
              />
            )}
            <Link
              to={href}
              className={cn(
                "relative inline-flex h-full items-center text-[11px] font-black uppercase tracking-[0.16em] transition-colors duration-200",
                isActive
                  ? "text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
            >
              {title}
              {isActive && (
                <span className="absolute bottom-1 left-0 right-0 h-0.5 rounded-full bg-primary" />
              )}
            </Link>
          </div>
        );
      })}
    </nav>
  );
}
