import { useEffect, useMemo, useState } from "react";
import {
  DndContext,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type DragEndEvent,
} from "@dnd-kit/core";
import {
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
  arrayMove,
} from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical } from "lucide-react";

import { Button } from "./Button";
import { EmptyState } from "./States";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import type { Ballot, Proposal } from "../api/types";

/** The props the panel accepts. */
export interface BallotPanelProps {
  /** The party the ranking belongs to. */
  partyID: number;
  /** The movies still in the running, in no particular order. */
  proposals: Proposal[];
  /** Whether the ranking stage is still open to the caller. */
  canRank: boolean;
  /** Re-reads the party after a change. */
  onChanged: () => void;
}

/** One row of the ranking, draggable into place. */
function RankRow({
  proposal,
  position,
  disabled,
}: {
  proposal: Proposal;
  position: number;
  disabled: boolean;
}) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } =
    useSortable({ id: proposal.id, disabled });

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
  };

  return (
    <li
      ref={setNodeRef}
      style={style}
      className={`flex items-center gap-3 rounded-xl border border-card-border bg-card px-4 py-3 ${
        isDragging ? "opacity-60 shadow-lg" : ""
      }`}
    >
      <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-primary/10 text-xs font-bold text-primary">
        {position}
      </span>
      <button
        type="button"
        className="cursor-grab touch-none text-slate-400 active:cursor-grabbing"
        aria-label={`${proposal.title}`}
        disabled={disabled}
        {...attributes}
        {...listeners}
      >
        <GripVertical className="h-5 w-5" />
      </button>
      <div className="min-w-0 flex-1">
        <p className="truncate text-sm font-semibold">{proposal.title}</p>
        <p className="truncate text-xs text-slate-500">{proposal.author}</p>
      </div>
    </li>
  );
}

/** The ranking stage: order the remaining movies and submit the ballot. */
export function BallotPanel({ partyID, proposals, canRank, onChanged }: BallotPanelProps) {
  const t = useT();
  const { notify } = useNotify();

  const [order, setOrder] = useState<Proposal[]>(proposals);
  const [mine, setMine] = useState<Ballot | null>(null);
  const [busy, setBusy] = useState(false);

  const sensors = useSensors(
    useSensor(PointerSensor),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  );

  const orderedIDs = useMemo(() => order.map((proposal) => proposal.id), [order]);

  useEffect(() => {
    // A party whose movie list changed must not keep a stale ordering.
    setOrder((current) => {
      const byID = new Map(proposals.map((proposal) => [proposal.id, proposal]));
      const kept = current.filter((proposal) => byID.has(proposal.id));
      const added = proposals.filter(
        (proposal) => !current.some((existing) => existing.id === proposal.id),
      );
      return [...kept, ...added];
    });
  }, [proposals]);

  useEffect(() => {
    api
      .myBallot(partyID)
      .then((ballot) => {
        setMine(ballot);
        if (ballot && ballot.rankings.length > 0) {
          const byID = new Map(proposals.map((proposal) => [proposal.id, proposal]));
          const restored = ballot.rankings
            .map((ranked) => byID.get(ranked.proposal_id))
            .filter((proposal): proposal is Proposal => proposal !== undefined);
          if (restored.length > 0) {
            setOrder(restored);
          }
        }
      })
      .catch(() => setMine(null));
  }, [partyID, proposals]);

  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event;
    if (!over || active.id === over.id) {
      return;
    }

    setOrder((current) => {
      const from = current.findIndex((proposal) => proposal.id === active.id);
      const to = current.findIndex((proposal) => proposal.id === over.id);
      if (from < 0 || to < 0) {
        return current;
      }
      return arrayMove(current, from, to);
    });
  };

  const handleSubmit = async () => {
    setBusy(true);
    try {
      await api.castBallot(partyID, orderedIDs);
      notify(t("ballot.submitted"), "success");
      onChanged();
    } catch (caught) {
      notify(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
        "error",
      );
    } finally {
      setBusy(false);
    }
  };

  if (proposals.length === 0) {
    return <EmptyState>{t("ballot.empty")}</EmptyState>;
  }

  return (
    <div className="flex flex-col gap-6">
      <p className="text-sm text-slate-600 dark:text-slate-300">{t("ballot.help")}</p>

      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragEnd={handleDragEnd}
      >
        <SortableContext items={orderedIDs} strategy={verticalListSortingStrategy}>
          <ul className="flex flex-col gap-2">
            {order.map((proposal, index) => (
              <RankRow
                key={proposal.id}
                proposal={proposal}
                position={index + 1}
                disabled={!canRank}
              />
            ))}
          </ul>
        </SortableContext>
      </DndContext>

      {mine ? (
        <p className="text-xs text-slate-500">{t("ballot.mine")}</p>
      ) : (
        <p className="text-xs text-slate-500">{t("ballot.notSubmitted")}</p>
      )}

      {canRank ? (
        <div>
          <Button size="lg" busy={busy} onClick={() => void handleSubmit()}>
            {mine ? t("ballot.resubmit") : t("ballot.submit")}
          </Button>
        </div>
      ) : null}
    </div>
  );
}