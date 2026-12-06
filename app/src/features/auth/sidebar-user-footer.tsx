import { Link, useRouterState } from "@tanstack/react-router";
import { LogOutIcon } from "lucide-react";
import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Separator } from "@/components/ui/separator";
import {
  SidebarFooter,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  useAuthMeQuery,
  useAuthMutations,
} from "@/features/auth/queries/useAuthQuery";
import { getUserInitials } from "@/features/auth/user-initials";
import { useIsMobile } from "@/hooks/useMobile";

export function SidebarUserFooter() {
  const { data: user } = useAuthMeQuery();
  const { logout } = useAuthMutations();
  const isMobile = useIsMobile();
  const pathname = useRouterState({ select: (s) => s.location.pathname });

  if (!user) {
    return null;
  }

  const initials = getUserInitials(user.name, user.email);
  const isProfileActive = pathname === "/profile";

  const handleSignOut = () => {
    logout.mutate();
  };

  return (
    <SidebarFooter>
      <Separator className="mb-1" />
      <SidebarMenu>
        <SidebarMenuItem>
          <SidebarMenuButton
            asChild
            size="lg"
            isActive={isProfileActive}
          >
            <Link
              to="/profile"
              aria-current={isProfileActive ? "page" : undefined}
            >
              <Avatar className="size-8 rounded-lg shrink-0">
                <AvatarFallback className="rounded-lg text-xs">
                  {initials}
                </AvatarFallback>
              </Avatar>
              <div className="grid flex-1 text-left text-sm leading-tight min-w-0">
                {user.name && (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <span className="truncate font-medium text-sidebar-foreground">
                        {user.name}
                      </span>
                    </TooltipTrigger>
                    <TooltipContent side="right">{user.name}</TooltipContent>
                  </Tooltip>
                )}
                {user.email && (
                  <Tooltip>
                    <TooltipTrigger asChild>
                      <span className="truncate text-xs text-muted-foreground">
                        {user.email}
                      </span>
                    </TooltipTrigger>
                    <TooltipContent side="right">{user.email}</TooltipContent>
                  </Tooltip>
                )}
              </div>
            </Link>
          </SidebarMenuButton>
        </SidebarMenuItem>
        <SidebarMenuItem>
          <SidebarMenuButton
            type="button"
            size={isMobile ? "lg" : "default"}
            tooltip="Sign out"
            onClick={handleSignOut}
            disabled={logout.isPending}
          >
            <LogOutIcon />
            <span>{logout.isPending ? "Signing out..." : "Sign out"}</span>
          </SidebarMenuButton>
        </SidebarMenuItem>
      </SidebarMenu>
    </SidebarFooter>
  );
}
