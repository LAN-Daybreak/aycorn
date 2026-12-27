import { createContext } from "react";

export type GitHubSession = {
  login: string;
  token: string;
  id: string;
};

export const GitHubContext = createContext<{
  session: GitHubSession | null;
  setSession: (next: GitHubSession | null) => void;
} | null>(null);
