import { useMutation, useQueryClient } from "@tanstack/react-query";
import { toast } from "sonner";
import {
  AUTH_ME_QUERY_KEY,
  getAuthEpoch,
  isAuthSessionCurrent,
} from "@/features/auth/auth-session";
import type { AuthUser } from "@/features/auth/types";
import {
  type ColorThemeId,
  syncUserColorTheme,
} from "@/features/theme/theme-registry";
import { apiJson } from "@/utils/api";

type UpdateThemeResponse = {
  user: AuthUser;
};

export function useUserThemeMutation() {
  const queryClient = useQueryClient();

  return useMutation<AuthUser, Error, ColorThemeId, { epoch: number }>({
    onMutate: () => ({ epoch: getAuthEpoch() }),
    mutationFn: async (theme) => {
      const data = await apiJson<UpdateThemeResponse>("/api/auth/theme", {
        method: "PUT",
        body: { theme },
        errorMessage: "Failed to update theme.",
      });
      return data.user;
    },
    onSuccess: (user, _theme, context) => {
      if (!context || !isAuthSessionCurrent(queryClient, context.epoch)) {
        return;
      }
      queryClient.setQueryData(AUTH_ME_QUERY_KEY, user);
      syncUserColorTheme(user.theme);
    },
    onError: (error) => {
      toast.error(error.message || "Failed to update theme.");
    },
  });
}
