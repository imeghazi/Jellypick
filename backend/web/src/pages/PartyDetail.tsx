import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import { ArrowRight, Plus, Settings } from "lucide-react";

import { Button } from "../components/Button";
import { ConfirmationModal } from "../components/ConfirmationModal";
import { StatusBadge } from "../components/StatusBadge";
import { EmptyState, ErrorState, Loading } from "../components/States";
import { BallotPanel } from "../components/BallotPanel";
import { ProposalsPanel } from "../components/ProposalsPanel";
import { ResultsPanel } from "../components/ResultsPanel";
import { VetoPanel } from "../components/VetoPanel";
import { PartySettingsModal } from "../modals/PartySettingsModal";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import { useSession } from "../state/session";
import type { Ballot, Party, PartyResult, Proposal, Veto } from "../api/types";

/** The stage a party moves to next, as the server names it. */
const nextStage = {
  OPEN: "VETOING",
  VETOING: "VOTING",
} as const satisfies Partial<Record<Party["status"], Party["status"]>>;

/** The page showing one party and the stage the caller is in. */
export function PartyDetail() {
  const { id } = useParams();
  const partyID = Number(id);

  const t = useT();
  const { notify } = useNotify();
  const { session } = useSession();

  const [party, setParty] = useState<Party | null>(null);
  const [proposals, setProposals] = useState<Proposal[]>([]);
  const [vetoes, setVetoes] = useState<Veto[]>([]);
  const [ballots, setBallots] = useState<Ballot[]>([]);
  const [results, setResults] = useState<PartyResult[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [settings, setSettings] = useState(false);
  const [advancing, setAdvancing] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      const [partyView, proposalList, vetoList] = await Promise.all([
        api.getParty(partyID),
        api.listProposals(partyID),
        api.listVetoes(partyID),
      ]);
      setParty(partyView);
      setProposals(proposalList);
      setVetoes(vetoList);

      // The server keeps the rankings and the tally sealed until the party
      // closes, so they are only requested then.
      if (partyView.status === "CLOSED") {
        const [ballotList, resultList] = await Promise.all([
          api.listBallots(partyID),
          api.results(partyID),
        ]);
        setBallots(ballotList);
        setResults(resultList);
      } else {
        setBallots([]);
        setResults([]);
      }
    } catch (caught) {
      setError(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
      );
    } finally {
      setLoading(false);
    }
  }, [partyID, t]);

  useEffect(() => {
    if (!Number.isInteger(partyID) || partyID <= 0) {
      setError(t("errors.party_not_found"));
      setLoading(false);
      return;
    }
    void load();
  }, [load, partyID, t]);

  const handleAdvance = async () => {
    setAdvancing(true);
    try {
      await api.advanceParty(partyID);
      notify(t("party.advanced"), "success");
      setAdvancing(false);
      await load();
    } catch (caught) {
      setAdvancing(false);
      notify(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
        "error",
      );
    }
  };

  if (loading) {
    return <Loading />;
  }

  if (error || party === null) {
    return (
      <div className="mx-auto max-w-3xl px-4 py-16">
        <ErrorState message={error ?? t("party.notFound")} retry={() => void load()} />
      </div>
    );
  }

  const isOwner = party.role === "OWNER";
  const participantID = party.participant_id ?? 0;
  const isAdmin = session?.is_admin ?? false;
  const canWithdrawAny = isOwner || isAdmin;
  const inVetoStage = party.status === "VETOING";
  const inVoteStage = party.status === "VOTING";
  const next = nextStage[party.status as keyof typeof nextStage];

  // The proposals still in the running are the ones nobody vetoed.
  const vetoedIDs = new Set(vetoes.map((veto) => veto.proposal_id));
  const surviving = proposals.filter((proposal) => !vetoedIDs.has(proposal.id));

  return (
    <div className="mx-auto max-w-5xl px-4 py-10">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="flex items-center gap-3">
            <h1 className="text-3xl font-black">{party.name}</h1>
            <StatusBadge status={party.status} />
          </div>
          <p className="mt-2 text-sm text-slate-500">
            {party.participants} {t("party.participants")}
            {" · "}
            {proposals.length} {t("party.proposals")}
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          {party.status === "OPEN" ? (
            <Link
              to={`/search?party=${party.id}`}
              className="inline-flex h-10 items-center gap-2 rounded-xl bg-primary px-5 text-sm font-semibold text-white shadow-md transition hover:bg-primary-hover"
            >
              <Plus className="h-4 w-4" />
              {t("search.propose")}
            </Link>
          ) : null}
          {isOwner && next ? (
            <Button
              variant="outline"
              icon={<ArrowRight className="h-4 w-4" />}
              onClick={() => setAdvancing(true)}
            >
              {t("party.advance")}
            </Button>
          ) : null}
          {isOwner ? (
            <Button
              variant="ghost"
              icon={<Settings className="h-4 w-4" />}
              onClick={() => setSettings(true)}
            >
              {t("party.settings")}
            </Button>
          ) : null}
        </div>
      </header>

      <div className="mt-10">
        {party.status === "OPEN" ? (
          <section>
            <h2 className="text-xl font-bold">{t("proposal.title")}</h2>
            <div className="mt-4">
              <ProposalsPanel
                partyID={partyID}
                proposals={proposals}
                participantID={participantID}
                canWithdrawAny={canWithdrawAny}
                onChanged={() => void load()}
              />
            </div>
          </section>
        ) : null}

        {inVetoStage ? (
          <VetoPanel
            partyID={partyID}
            proposals={surviving}
            vetoes={vetoes}
            canVeto={party.role !== "NONE"}
            onChanged={() => void load()}
          />
        ) : null}

        {inVoteStage || party.status === "CLOSED" ? (
          <div className="flex flex-col gap-12">
            {inVoteStage ? (
              <section>
                <h2 className="text-xl font-bold">{t("ballot.title")}</h2>
                <div className="mt-4">
                  <BallotPanel
                    partyID={partyID}
                    proposals={surviving}
                    canRank={party.role !== "NONE"}
                    onChanged={() => void load()}
                  />
                </div>
              </section>
            ) : null}

            {ballots.length > 0 ? (
              <section>
                <h2 className="text-xl font-bold">{t("ballot.everyone")}</h2>
                <ul className="mt-4 flex flex-col gap-4">
                  {ballots.map((ballot) => (
                    <li
                      key={ballot.participant_id}
                      className="rounded-2xl border border-card-border bg-card p-4"
                    >
                      <p className="text-sm font-bold">{ballot.participant}</p>
                      <ol className="mt-2 flex flex-col gap-1 text-sm text-slate-600 dark:text-slate-300">
                        {ballot.rankings.map((ranked) => (
                          <li key={ranked.proposal_id}>
                            {ranked.rank}. {ranked.title}
                          </li>
                        ))}
                      </ol>
                    </li>
                  ))}
                </ul>
              </section>
            ) : null}

            <section>
              <h2 className="text-xl font-bold">{t("results.title")}</h2>
              <div className="mt-4">
                <ResultsPanel results={results} />
              </div>
            </section>
          </div>
        ) : null}

        {party.status === "CLOSED" && results.length === 0 ? (
          <EmptyState>{t("results.empty")}</EmptyState>
        ) : null}
      </div>

      {settings ? (
        <PartySettingsModal
          party={party}
          onClose={() => setSettings(false)}
          onChanged={() => void load()}
        />
      ) : null}

      {advancing && next ? (
        <ConfirmationModal
          title={t("party.advanceTitle")}
          body={t("party.advanceBody", { status: t(`status.${next}`) })}
          confirmLabel={t("party.advance")}
          cancelLabel={t("common.cancel")}
          busy={false}
          onConfirm={() => void handleAdvance()}
          onCancel={() => setAdvancing(false)}
        />
      ) : null}
    </div>
  );
}