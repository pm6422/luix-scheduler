import { Outlet, useNavigate } from "react-router-dom";
import { BackButton, Separator } from "@luixtech/ui";
import { UserIcon as UserBoldDuotone } from "@solar-icons/react/bold-duotone";
import { SubSidebar } from "@/components/sub-sidebar";

export function AdminLayout() {
  const navigate = useNavigate();

  const sidebarNavItems = [
    {
      title: "Users",
      href: "/admin",
      icon: <UserBoldDuotone size={18} />,
    },
  ];

  return (
    <div className="flex flex-col w-full font-sans">
      <div className="flex items-center justify-between gap-4">
        <div className="space-y-1">
          <h1 className="text-xl sm:text-2xl md:text-3xl font-black tracking-tight text-foreground">
            Admin Management
          </h1>
          <p className="text-xs md:text-sm text-muted-foreground">
            Manage synchronized user identities, administrative roles, and
            access control policies.
          </p>
        </div>
        <BackButton
          variant="icon"
          onClick={() => navigate("/account")}
          className="md:hidden shrink-0"
        />
      </div>
      <Separator className="my-6" />
      <div className="flex flex-1 flex-col space-y-6 lg:flex-row lg:space-x-6 lg:space-y-0 w-full">
        <aside className="lg:w-[200px] flex-none">
          <SubSidebar items={sidebarNavItems} />
        </aside>
        <div className="flex-1 min-w-0 overflow-hidden">
          <Outlet />
        </div>
      </div>
    </div>
  );
}
