import { useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { clearSessionAccess } from "./review-query-state";
import { GitHubContext, type GitHubSession } from "./session";

export function GitHubProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<GitHubSession | null>(null);
  const client = useQueryClient();
  const id = session?.id;
  useEffect(() => {
    if (!id) return;
    // Removal destroys outstanding requests, cached private PRs, and session access state.
    return () => {
      clearSessionAccess(id);
      client.removeQueries({ queryKey: ["github-reviews", id] });
    };
  }, [client, id]);
  return (
    <GitHubContext.Provider value={{ session, setSession }}>
      {children}
    </GitHubContext.Provider>
  );
}
