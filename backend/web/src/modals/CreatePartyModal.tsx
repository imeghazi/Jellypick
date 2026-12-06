import { useState, type FormEvent } from "react";

import { Button } from "../components/Button";
import { Input } from "../components/Input";
import { Modal } from "../components/Modal";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import type { CreatedParty } from "../api/types";

/** The props the sheet accepts. */
export interface CreatePartyModalProps {
  /** Closes the sheet. */
  onClose: () => void;
  /** Runs after the party was created and its invite link is on screen. */
  onCreated: () => void;
}

/** The sheet that creates a party and hands back its invite link. */
export function CreatePartyModal({ onClose, onCreated }: CreatePartyModalProps) {
  const t = useT();
  const { notify } = useNotify();

  const [name, setName] = useState("");
  const [maxProposals, setMaxProposals] = useState(0);
  const [maxVetos, setMaxVetos] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [created, setCreated] = useState<CreatedParty | null>(null);

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      setCreated(await api.createParty(name.trim(), maxProposals, maxVetos));
      notify(t("party.created", { name: name.trim() }), "success");
    } catch (caught) {
      setError(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
      );
    } finally {
      setBusy(false);
    }
  };

  if (created) {
    return (
      <Modal title={t("party.inviteLink")} onClose={onCreated} width="md">
        <p className="text-sm text-slate-600 dark:text-slate-300">{t("party.inviteHelp")}</p>
        <code className="mt-4 block break-all rounded-lg bg-surface px-4 py-3 text-xs">
          {created.invite_url}
        </code>
        <div className="mt-6 flex justify-end gap-3">
          <Button variant="ghost" onClick={onCreated}>
            {t("common.close")}
          </Button>
          <Button onClick={onCreated}>{t("common.details")}</Button>
        </div>
      </Modal>
    );
  }

  return (
    <Modal title={t("party.createTitle")} onClose={onClose} width="md">
      <form onSubmit={handleSubmit} className="flex flex-col gap-4">
        <Input
          label={t("party.name")}
          placeholder={t("party.namePlaceholder")}
          value={name}
          onChange={(event) => setName(event.target.value)}
          required
        />
        <Input
          label={t("party.maxProposals")}
          type="number"
          min={0}
          value={maxProposals}
          onChange={(event) => setMaxProposals(Number(event.target.value))}
        />
        <Input
          label={t("party.maxVetos")}
          type="number"
          min={0}
          value={maxVetos}
          onChange={(event) => setMaxVetos(Number(event.target.value))}
        />
        <p className="text-xs text-slate-500">{t("party.quotasHelp")}</p>
        {error ? <p className="text-sm text-red-500">{error}</p> : null}
        <div className="mt-2 flex justify-end gap-3">
          <Button variant="ghost" onClick={onClose} disabled={busy}>
            {t("common.cancel")}
          </Button>
          <Button type="submit" busy={busy}>
            {t("party.create")}
          </Button>
        </div>
      </form>
    </Modal>
  );
}