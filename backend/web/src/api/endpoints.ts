import { del, get, patch, post, put } from "./client";
import type {
  AdminParty,
  AdminPartyDetail,
  AdminSession,
  AdminUser,
  AuthConfig,
  Ballot,
  CreatedParty,
  Invite,
  JoinedParty,
  Me,
  MovieDetails,
  Party,
  PartyResult,
  Proposal,
  Revoked,
  SearchMovie,
  UserRole,
  Veto,
} from "./types";

/** Every call the browser makes, typed against the server payloads. */
export const api = {
  authConfig: () => get<AuthConfig>("/auth/config"),
  me: () => get<Me>("/me"),
  localLogin: (username: string, password: string) =>
    post<Me>("/auth/local/login", { username, password }),
  logout: () => post<null>("/auth/logout"),

  listParties: () => get<Party[]>("/parties"),
  getParty: (id: number) => get<Party>(`/parties/${id}`),
  createParty: (name: string, maxProposals: number, maxVetos: number) =>
    post<CreatedParty>("/parties", {
      name,
      max_proposals: maxProposals,
      max_vetos: maxVetos,
    }),
  updateParty: (
    id: number,
    changes: { name?: string; max_proposals?: number; max_vetos?: number },
  ) => patch<Party>(`/parties/${id}`, changes),
  advanceParty: (id: number) => post<Party>(`/parties/${id}/advance`),
  rotateInvite: (id: number) => post<Invite>(`/parties/${id}/invite/rotate`),
  toggleInvite: (id: number, enabled: boolean) =>
    post<Party>(`/parties/${id}/invite/toggle`, { enabled }),

  joinParty: (id: number, inviteToken: string, displayName: string) =>
    post<JoinedParty>(`/parties/${id}/join`, {
      invite_token: inviteToken,
      display_name: displayName,
    }),
  recoverGuest: (recoveryCode: string) =>
    post<JoinedParty>("/guests/recover", { recovery_code: recoveryCode }),

  listProposals: (id: number) => get<Proposal[]>(`/parties/${id}/proposals`),
  propose: (id: number, tmdbID: number) =>
    post<Proposal>(`/parties/${id}/proposals`, { tmdb_id: tmdbID }),
  withdrawProposal: (id: number, proposalID: number) =>
    del<null>(`/parties/${id}/proposals/${proposalID}`),

  listVetoes: (id: number) => get<Veto[]>(`/parties/${id}/vetoes`),
  castVeto: (id: number, proposalID: number) =>
    post<Veto>(`/parties/${id}/vetoes`, { proposal_id: proposalID }),

  castBallot: (id: number, rankings: number[]) =>
    put<Ballot>(`/parties/${id}/ballot`, { rankings }),
  myBallot: (id: number) => get<Ballot | null>(`/parties/${id}/ballot`),
  listBallots: (id: number) => get<Ballot[]>(`/parties/${id}/ballots`),
  results: (id: number) => get<PartyResult[]>(`/parties/${id}/results`),

  searchMovies: (query: string) =>
    get<SearchMovie[]>(`/tmdb/search?q=${encodeURIComponent(query)}`),
  movieDetails: (tmdbID: number) => get<MovieDetails>(`/tmdb/movies/${tmdbID}`),

  adminListParties: () => get<AdminParty[]>("/admin/parties"),
  adminGetParty: (id: number) => get<AdminPartyDetail>(`/admin/parties/${id}`),
  adminListUsers: () => get<AdminUser[]>("/admin/users"),
  adminUpdateUser: (id: number, role: UserRole) =>
    patch<AdminUser>(`/admin/users/${id}`, { role }),
  adminListSessions: () => get<AdminSession[]>("/admin/sessions"),
  adminRevokeSession: (id: number) => del<Revoked>(`/admin/sessions/${id}`),
  adminRevokeUserSessions: (id: number) =>
    del<Revoked>(`/admin/users/${id}/sessions`),
  adminRevokeGuestSessions: (id: number) =>
    del<Revoked>(`/admin/guests/${id}/sessions`),
};