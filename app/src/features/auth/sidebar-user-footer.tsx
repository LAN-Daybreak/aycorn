import { LogOutIcon } from "lucide-react";
import {
  SidebarFooter,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";
import { Separator } from "@/components/ui/separator";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  useAuthMeQuery,
  useAuthMutations,
} from "@/features/auth/queries/useAuthQuery";
import { useIsMobile } from "@/hooks/useMobile";

export function SidebarUserFooter() {
  const { data: user } = useAuthMeQuery();
  const { logout } = useAuthMutations();
  const isMobile = useIsMobile();

  if (!user) {
    return null;
  }

  const handleSignOut = () => {
    logout.mutate();
  };

  return (
    <SidebarFooter>
      <Separator className="mb-1" />
      <div className="px-2 py-1 min-w-0">
        {user.name && (
          <Tooltip>
            <TooltipTrigger asChild>
              <p className="truncate text-sm font-medium text-sidebar-foreground">
                {user.name}
              </p>
            </TooltipTrigger>
            <TooltipContent side="right">{user.name}</TooltipContent>
          </Tooltip>
        )}
        {user.email && (
          <Tooltip>
            <TooltipTrigger asChild>
              <p className="truncate text-xs text-muted-foreground">
                {user.email}
              </p>
            </TooltipTrigger>
            <TooltipContent side="right">{user.email}</TooltipContent>
          </Tooltip>
        )}
      </div>
      <SidebarMenu>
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
