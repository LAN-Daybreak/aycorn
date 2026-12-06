export type ApiToken = {
  id: number;
  userId: number;
  name: string;
  tokenPrefix: string;
  createdAt: number;
  lastUsedAt: number | null;
  expiresAt: number | null;
};

export type CreatedApiToken = ApiToken & {
  token: string;
};

export type OAuthGrant = {
  clientId: string;
  clientName: string;
  scope: string;
  createdAt: number;
  lastUsedAt: number | null;
};

export type McpTokensResponse = {
  tokens: ApiToken[];
  oauthGrants: OAuthGrant[];
  mcpEndpoint: string;
};

export type OAuthAuthorizeInfo = {
  clientId: string;
  clientName: string;
  redirectUri: string;
  scope: string;
  resource: string;
  state: string;
};

export type OAuthAuthorizeDecisionInput = {
  decision: "approve" | "deny";
  clientId: string;
  redirectUri: string;
  responseType: string;
  scope: string;
  state: string;
  codeChallenge: string;
  codeChallengeMethod: string;
  resource: string;
};
