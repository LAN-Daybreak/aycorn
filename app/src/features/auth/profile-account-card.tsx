import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { useAuthMeQuery } from "@/features/auth/queries/useAuthQuery";
import { getUserInitials } from "@/features/auth/user-initials";

export function ProfileAccountCard() {
  const { data: user } = useAuthMeQuery();

  if (!user) {
    return null;
  }

  const initials = getUserInitials(user.name, user.email);

  return (
    <Card>
      <CardHeader className="flex flex-row items-center gap-4 space-y-0">
        <Avatar className="size-12 rounded-lg shrink-0">
          <AvatarFallback className="rounded-lg text-sm font-medium">
            {initials}
          </AvatarFallback>
        </Avatar>
        <div className="min-w-0 flex-1 space-y-1">
          <CardTitle className="text-lg">Account</CardTitle>
          <CardDescription>
            Your signed-in account details.
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        <dl className="grid gap-4 sm:grid-cols-2">
          <div className="min-w-0 space-y-1">
            <dt className="text-xs font-medium text-muted-foreground">Name</dt>
            <dd className="min-w-0">
              {user.name ? (
                <Tooltip>
                  <TooltipTrigger asChild>
                    <span className="block truncate text-sm font-medium text-foreground">
                      {user.name}
                    </span>
                  </TooltipTrigger>
                  <TooltipContent>{user.name}</TooltipContent>
                </Tooltip>
              ) : (
                <span className="text-sm text-muted-foreground">—</span>
              )}
            </dd>
          </div>
          <div className="min-w-0 space-y-1">
            <dt className="text-xs font-medium text-muted-foreground">Email</dt>
            <dd className="min-w-0">
              {user.email ? (
                <Tooltip>
                  <TooltipTrigger asChild>
                    <span className="block truncate text-sm font-medium text-foreground">
                      {user.email}
                    </span>
                  </TooltipTrigger>
                  <TooltipContent>{user.email}</TooltipContent>
                </Tooltip>
              ) : (
                <span className="text-sm text-muted-foreground">—</span>
              )}
            </dd>
          </div>
        </dl>
      </CardContent>
    </Card>
  );
}
