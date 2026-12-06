import type React from "react";
import { Link } from "@tanstack/react-router";
import {
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { useIsMobile } from "@/hooks/useMobile";

type NavItem = {
  title: string;
  url: string;
  icon?: React.ComponentType;
  badge?: React.ReactElement;
};

export function NavGroup({
  items,
  label,
  ...props
}: {
  items: NavItem[];
  label?: string;
} & React.ComponentPropsWithoutRef<typeof SidebarGroup>) {
  const isMobile = useIsMobile();

  return (
    <SidebarGroup {...props}>
      {label && <SidebarGroupLabel>{label}</SidebarGroupLabel>}
      <SidebarGroupContent className="flex flex-col gap-2">
        <SidebarMenu>
          {items.map((item) => (
            <SidebarMenuItem key={item.title}>
              <SidebarMenuButton
                size={isMobile ? "lg" : "default"}
                tooltip={item.title}
                asChild
              >
                <Link to={item.url} className="flex">
                  {item.icon && <item.icon />}
                  <span>{item.title}</span>
                </Link>
              </SidebarMenuButton>
              {item.badge && <SidebarMenuBadge>{item.badge}</SidebarMenuBadge>}
            </SidebarMenuItem>
          ))}
        </SidebarMenu>
      </SidebarGroupContent>
    </SidebarGroup>
  );
}
