import { createRoot } from "react-dom/client";
import { DndProvider } from "react-dnd";
import { HTML5Backend } from "react-dnd-html5-backend";
import { createRouter, RouterProvider } from "@tanstack/react-router";
import { ThemeProvider } from "next-themes";
import { routeTree } from "@/routeTree.gen";
import "@/index.css";
import "katex/dist/katex.min.css";
import { applyCachedColorTheme } from "@/features/theme/theme-registry";
import {
  MutationCache,
  QueryCache,
  QueryClient,
  QueryClientProvider,
} from "@tanstack/react-query";
import { AuthGate } from "@/features/auth/auth-gate";
import { RouteErrorFallback } from "@/components/route-error-fallback";
import {
  handleUnauthorized,
  installAuthBroadcastListener,
  installAuthFetchInterceptor,
  isUnauthorizedError,
} from "@/features/auth/auth-session";

export const router = createRouter({
  routeTree,
  defaultPreload: "intent",
  scrollRestoration: true,
  defaultErrorComponent: RouteErrorFallback,
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

export const queryClient = new QueryClient({
  queryCache: new QueryCache({
    onError: (error) => {
      if (isUnauthorizedError(error)) {
        handleUnauthorized(queryClient);
      }
    },
  }),
  mutationCache: new MutationCache({
    onError: (error) => {
      if (isUnauthorizedError(error)) {
        handleUnauthorized(queryClient);
      }
    },
  }),
});

installAuthFetchInterceptor((requestEpoch) => {
  handleUnauthorized(queryClient, requestEpoch);
});
installAuthBroadcastListener(queryClient, () => {
  router.history.replace("/");
});

applyCachedColorTheme();

createRoot(document.getElementById("root")!).render(
  <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
    <QueryClientProvider client={queryClient}>
      <AuthGate>
        {/* Keep one HTML5 backend across task page and drawer editor remounts. */}
        <DndProvider backend={HTML5Backend}>
          <RouterProvider router={router} />
        </DndProvider>
      </AuthGate>
    </QueryClientProvider>
  </ThemeProvider>,
);
