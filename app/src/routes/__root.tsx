import * as React from "react";
import { Outlet, createRootRoute, useRouterState } from "@tanstack/react-router";
import { AppSidebar } from "@/components/sidebar/AppSidebar";
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { useSidebar } from "@/components/ui/sidebar-context";

export const Route = createRootRoute({
  component: RootComponent,
});

function MobileSidebarClose() {
  const { isMobile, setOpenMobile } = useSidebar();
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  React.useEffect(() => {
    if (isMobile) setOpenMobile(false);
  }, [pathname, isMobile, setOpenMobile]);

  React.useEffect(() => {
    if (!isMobile) return;
    const handleClick = (e: MouseEvent) => {
      const target = e.target as HTMLElement;
      if (target.closest("[data-sidebar]") && target.closest("a")) {
        setOpenMobile(false);
      }
    };
    document.addEventListener("click", handleClick);
    return () => document.removeEventListener("click", handleClick);
  }, [isMobile, setOpenMobile]);

  return null;
}

function RootComponent() {
  const pathname = useRouterState({ select: (s) => s.location.pathname });
  const sidebarCookie = document.cookie
    .split("; ")
    .find((c) => c.startsWith("sidebar_state="))
    ?.split("=")[1];
  const defaultSidebarOpen = sidebarCookie !== "false";

  if (pathname === "/oauth/authorize") {
    return <Outlet />;
  }

  return (
    <SidebarProvider
      defaultOpen={defaultSidebarOpen}
      style={
        {
          "--sidebar-width": "calc(var(--spacing) * 72)",
          "--header-height": "calc(var(--spacing) * 12)",
        } as React.CSSProperties
      }
    >
      <MobileSidebarClose />
      <AppSidebar variant="inset" />
      <SidebarInset>
        {/* Route errors render inside the shell via the router's
            defaultErrorComponent (main.tsx), which wraps every match. */}
        <Outlet />
      </SidebarInset>
    </SidebarProvider>
  );
}
