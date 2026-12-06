/** The lifecycle stage a party is in, mirroring the server vocabulary. */
export type PartyStatus = "OPEN" | "VETOING" | "VOTING" | "CLOSED";

/** The place a caller holds inside one party. */
export type PartyRole = "OWNER" | "MEMBER" | "GUEST" | "NONE";

/** The tier a member account holds across the whole instance. */
export type UserRole = "MEMBER" | "ADMIN";

/** Whether the signed-in caller is a member account or an invited guest. */
export type AccountKind = "member" | "guest";

/** The public view of one party, as the list and detail routes return it. */
export interface Party {
  id: number;
  name: string;
  status: PartyStatus;
  owner_id: number;
  max_proposals: number;
  max_vetos: number;
  role: PartyRole;
  participant_id?: number;
  participants: number;
  proposals?: number;
  invite_enabled: boolean;
  created_at: string;
  closed_at?: string | null;
}

/** A newly created party together with its one-time invite token. */
export interface CreatedParty {
  party: Party;
  invite_token: string;
  invite_url: string;
}

/** A freshly generated invite token for an existing party. */
export interface Invite {
  invite_token: string;
  invite_url: string;
}

/** The outcome of joining or recovering into a party. */
export interface JoinedParty {
  party: Party;
  role: PartyRole;
  recovery_code?: string;
}

/** One movie submitted to a party. */
export interface Proposal {
  id: number;
  tmdb_id: number;
  title: string;
  poster_path?: string;
  poster_url?: string;
  author_id: number;
  author: string;
  vetos: number;
  created_at: string;
}

/** One movie removed during the veto stage. */
export interface Veto {
  id: number;
  proposal_id: number;
  title: string;
  author: string;
  vetoer: string;
  created_at: string;
}

/** One position of a participant ranking. */
export interface RankedMovie {
  rank: number;
  proposal_id: number;
  title: string;
  author: string;
}

/** One participant's ranking. */
export interface Ballot {
  participant_id: number;
  participant: string;
  rankings: RankedMovie[];
}

/** One row of the outcome of a party. */
export interface PartyResult {
  proposal_id: number;
  title: string;
  author: string;
  score: number;
  rank: number;
  vetoed: boolean;
}

/** One movie as the provider reports it in a search result. */
export interface SearchMovie {
  tmdb_id: number;
  title: string;
  poster_path?: string;
  poster_url?: string;
  overview?: string;
  release_date?: string;
}

/** The full metadata the provider holds about one movie. */
export interface MovieDetails {
  tmdb_id: number;
  title: string;
  poster_url?: string;
  overview?: string;
  release_date?: string;
  runtime?: number;
}

/** What the server offers at sign-in time. */
export interface AuthConfig {
  oidc_enabled: boolean;
  oidc_provider_name?: string;
  local_enabled: boolean;
}

/** The signed-in caller, member or guest. */
export interface Me {
  kind: AccountKind;
  user_id?: number;
  guest_id?: number;
  global_role?: UserRole;
  display_name: string;
  is_admin: boolean;
}

/** One party in the administrator oversight list. */
export interface AdminParty {
  id: number;
  name: string;
  status: PartyStatus;
  owner: string;
  participants: number;
  proposals: number;
  created_at: string;
  closed_at?: string | null;
}

/** One person taking part in a party, as an administrator sees it. */
export interface AdminParticipant {
  id: number;
  name: string;
  role: PartyRole;
  member: boolean;
}

/** One movie of a party, as an administrator sees it. */
export interface AdminProposal {
  id: number;
  title: string;
  author: string;
  vetos: number;
}

/** One party with its people and its movies. */
export interface AdminPartyDetail {
  party: AdminParty;
  participants: AdminParticipant[];
  proposals: AdminProposal[];
}

/** One member account. */
export interface AdminUser {
  id: number;
  display_name: string;
  email?: string;
  role: UserRole;
  local: boolean;
  sessions: number;
  created_at: string;
}

/** One open session. */
export interface AdminSession {
  id: number;
  account: string;
  kind: AccountKind;
  ip: string;
  user_agent: string;
  created_at: string;
  last_seen_at: string;
  expires_at: string;
}

/** How many sessions an administrator ended. */
export interface Revoked {
  revoked: number;
}

/** The error envelope every failing route answers with. */
export interface ErrorBody {
  code: string;
  message: string;
  details?: unknown;
}

export interface ErrorEnvelope {
  error: ErrorBody;
}