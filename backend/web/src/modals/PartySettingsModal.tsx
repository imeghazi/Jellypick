import { useState, type FormEvent } from "react";
import { Copy, Link as LinkIcon, RefreshCw } from "lucide-react";

import { Button } from "../components/Button";
import { Input } from "../components/Input";
import { Modal } from "../components/Modal";
import { ConfirmationModal } from "../components/ConfirmationModal";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import type { Invite, Party } from "../api/types";

/** The props the sheet accepts. */
export interface PartySettingsModalProps {
  /** The party to configure. */
  party: Party;
  /** Closes the sheet. */
  onClose: () => void;
  /** Re-reads the party after a change. */
  onChanged: () => void;
}

/** Copies text to the clipboard, reporting whether it worked. */
async function copyToClipboard(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

/** The sheet the host uses to configure a party and its invite link. */
export function PartySettingsModal({ party, onClose, onChanged }: PartySettingsModalProps) {
  const t = useT();
  const { notify } = useNotify();

  const [name, setName] = useState(party.name);
  const [maxProposals, setMaxProposals] = useState(party.max_proposals);
  const [maxVetos, setMaxVetos] = useState(party.max_vetos);
  const [invite, setInvite] = useState<Invite | null>(null);
  const [inviteEnabled, setInviteEnabled] = useState(party.invite_enabled);
  const [rotating, setRotating] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleError = (caught: unknown) => {
    setError(
      caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
    );
  };

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.updateParty(party.id, {
        name: name.trim(),
        max_proposals: maxProposals,
        max_vetos: maxVetos,
      });
      notify(t("party.updated"), "success");
      onChanged();
      onClose();
    } catch (caught) {
      handleError(caught);
    } finally {
      setBusy(false);
    }
  };

  const handleToggleInvite = async () => {
    setBusy(true);
    setError(null);
    try {
      await api.toggleInvite(party.id, !inviteEnabled);
      setInviteEnabled((current) => !current);
      notify(t("party.updated"), "success");
      onChanged();
    } catch (caught) {
      handleError(caught);
    } finally {
      setBusy(false);
    }
  };

  const handleRotate = async () => {
    setBusy(true);
    setError(null);
    try {
      setInvite(await api.rotateInvite(party.id));
      setInviteEnabled(true);
      notify(t("party.updated"), "success");
      onChanged();
    } catch (caught) {
      handleError(caught);
    } finally {
      setBusy(false);
      setRotating(false);
    }
  };

  const handleCopy = async (text: string) => {
    const copied = await copyToClipboard(text);
    notify(copied ? t("notify.copied") : t("notify.copyFailed"), copied ? "success" : "error");
  };

  return (
    <Modal title={t("party.settings")} onClose={onClose} width="md">
      <form onSubmit={handleSubmit} className="flex flex-col gap-4">
        <Input
          label={t("party.name")}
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
        {error ? <p className="text-sm text-red-500">{error}</p> : null}
        <div className="flex justify-end">
          <Button type="submit" busy={busy}>
            {t("common.save")}
          </Button>
        </div>
      </form>

      <div className="mt-8 border-t border-card-border pt-6">
        <h3 className="text-sm font-bold">{t("party.inviteLink")}</h3>
        <p className="mt-2 text-xs text-slate-500">{t("party.inviteHelp")}</p>

        <label className="mt-4 flex items-center gap-3 text-sm">
          <input
            type="checkbox"
            checked={inviteEnabled}
            disabled={busy}
            onChange={() => void handleToggleInvite()}
            className="h-4 w-4 rounded border-card-border"
          />
          {inviteEnabled ? t("party.inviteEnabled") : t("party.inviteDisabled")}
        </label>

        {invite ? (
          <div className="mt-4">
            <code className="block break-all rounded-lg bg-surface px-4 py-3 text-xs">
              {invite.invite_url}
            </code>
            <div className="mt-3">
              <Button
                size="sm"
                variant="outline"
                icon={<Copy className="h-3.5 w-3.5" />}
                onClick={() => void handleCopy(invite.invite_url)}
              >
                {t("party.copyInvite")}
              </Button>
            </div>
          </div>
        ) : null}

        <div className="mt-4">
          <Button
            size="sm"
            variant="outline"
            busy={rotating}
            icon={<RefreshCw className="h-3.5 w-3.5" />}
            onClick={() => setRotating(true)}
          >
            {t("party.rotateInvite")}
          </Button>
        </div>
      </div>

      {rotating ? (
        <ConfirmationModal
          title={t("party.rotateInvite")}
          body={t("party.rotateInviteConfirm")}
          confirmLabel={t("party.rotateInvite")}
          cancelLabel={t("common.cancel")}
          danger
          busy={busy}
          onConfirm={() => void handleRotate()}
          onCancel={() => setRotating(false)}
        />
      ) : null}

      <div className="mt-6 flex items-center gap-2 text-xs text-slate-400">
        <LinkIcon className="h-3.5 w-3.5" />
        {t("party.createdOn", { date: new Date(party.created_at).toLocaleString() })}
      </div>
    </Modal>
  );
}