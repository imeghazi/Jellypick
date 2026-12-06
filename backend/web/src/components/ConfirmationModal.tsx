import { Button } from "./Button";
import { Modal } from "./Modal";

/** The props the confirmation accepts. */
export interface ConfirmationModalProps {
  /** The heading painted at the top of the sheet. */
  title: string;
  /** The question painted in the body. */
  body: string;
  /** The label of the accepting button. */
  confirmLabel: string;
  /** The label of the refusing button. */
  cancelLabel: string;
  /** Whether the accepting button is painted as destructive. */
  danger?: boolean;
  /** Whether the action is running. */
  busy?: boolean;
  /** Runs the accepted action. */
  onConfirm: () => void;
  /** Closes the sheet without acting. */
  onCancel: () => void;
}

/** A sheet that asks before running a consequential action. */
export function ConfirmationModal({
  title,
  body,
  confirmLabel,
  cancelLabel,
  danger = false,
  busy = false,
  onConfirm,
  onCancel,
}: ConfirmationModalProps) {
  return (
    <Modal title={title} onClose={onCancel} width="sm">
      <p className="text-sm text-slate-600 dark:text-slate-300">{body}</p>
      <div className="mt-6 flex justify-end gap-3">
        <Button variant="ghost" onClick={onCancel} disabled={busy}>
          {cancelLabel}
        </Button>
        <Button
          variant={danger ? "danger" : "primary"}
          onClick={onConfirm}
          busy={busy}
        >
          {confirmLabel}
        </Button>
      </div>
    </Modal>
  );
}