import React from "react";
import { Link } from "@tanstack/react-router";
import { NavPinnedProjects } from "@/components/sidebar/NavPinnedProjects";
import { NavGroup } from "@/components/sidebar/NavGroup";
import {
  Sidebar,
  SidebarContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import {
  CalendarClockIcon,
  ClipboardListIcon,
  FolderIcon,
  LinkIcon,
  SettingsIcon,
  Squirrel,
  TagsIcon,
  WorkflowIcon,
} from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { SidebarUserFooter } from "@/features/auth/sidebar-user-footer";

const data = {
  navMain: [
    {
      title: "Projects",
      url: "/",
      icon: FolderIcon,
      badge: <Badge className="text-xs py-0.5 -rotate-2">Updated!</Badge>,
    },
    {
      title: "My Work",
      url: "/usage",
      icon: ClipboardListIcon,
    },
    {
      title: "Upcoming",
      url: "/upcoming",
      icon: CalendarClockIcon,
    },
  ],
  navConfigure: [
    {
      title: "Workflows",
      url: "/workflows",
      icon: WorkflowIcon,
    },
    {
      title: "Task Types",
      url: "/task-types",
      icon: TagsIcon,
    },
    {
      title: "Task Links",
      url: "/task-links",
      icon: LinkIcon,
    },
  ],
  navSecondary: [
    {
      title: "Settings",
      url: "/settings",
      icon: SettingsIcon,
    },
  ],
};

export function AppSidebar({ ...props }: React.ComponentProps<typeof Sidebar>) {
  return (
    <Sidebar collapsible="offcanvas" {...props}>
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton
              asChild
              className="data-[slot=sidebar-menu-button]:p-1.5!"
            >
              <Link to="/">
                <Squirrel className="size-5!" />
                <span className="text-base font-semibold">Aycorn Corp.</span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>
      <SidebarContent>
        <NavGroup items={data.navMain} />
        <NavGroup items={data.navConfigure} label="Configuration" />
        <NavPinnedProjects />
        <NavGroup items={data.navSecondary} className="mt-auto" />
      </SidebarContent>
      <SidebarUserFooter />
    </Sidebar>
  );
}
