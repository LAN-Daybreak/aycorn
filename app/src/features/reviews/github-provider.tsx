import { useEffect, useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { GitHubContext, type GitHubSession } from "./session";

export function GitHubProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<GitHubSession | null>(null);
  const client = useQueryClient();
  const id = session?.id;
  useEffect(() => {
    if (!id) return;
    // Removal destroys outstanding requests as well as cached private PRs.
    return () => client.removeQueries({ queryKey: ["github-reviews", id] });
  }, [client, id]);
  return (
    <GitHubContext.Provider value={{ session, setSession }}>
      {children}
    </GitHubContext.Provider>
  );
}
