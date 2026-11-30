import { useId, useState } from "react";
import type { LibraryApp, Uninstalled } from "../library/types";
import { errorMessage } from "../library/useLibrary";
import { sentence } from "../library/view";
import { Modal } from "./Modal";

/**
 * Confirms uninstalling an app. Its saved data is kept unless the user says
 * otherwise, which the button then spells out.
 */
export function UninstallDialog({
  app,
  uninstall,
  onDone,
  onClose,
}: {
  app: LibraryApp;
  uninstall: (id: string, deleteData: boolean) => Promise<Uninstalled>;
  onDone: (result: Uninstalled) => void;
  onClose: () => void;
}) {
  const [deleteData, setDeleteData] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const confirm = async () => {
    setRemoving(true);
    setError(null);
    try {
      onDone(await uninstall(app.id, deleteData));
    } catch (err) {
      setError(errorMessage(err));
      setRemoving(false);
    }
  };

  return (
    <Modal title={`Uninstall ${app.name}?`} busy={removing} onClose={onClose}>
      <p className="uninstall__what">
        This removes every installed version of {app.name}, its logs, and its launch history
        {app.source.kind === "folder" ? `. The original in ${app.source.label} isn't touched.` : "."}
      </p>
      <fieldset className="uninstall__data" disabled={removing}>
        <legend>What it has saved</legend>
        <DataChoice
          label="Keep its data"
          hint={`Installing ${app.name} again picks up where you left off.`}
          autoFocus
          checked={!deleteData}
          onChoose={() => setDeleteData(false)}
        />
        <DataChoice
          label="Delete its data too"
          hint="Everything it has saved in Cubby is deleted for good. This can't be undone."
          danger
          checked={deleteData}
          onChoose={() => setDeleteData(true)}
        />
      </fieldset>
      {error && (
        <div className="install__error" role="alert">
          <p>{sentence(error)}</p>
        </div>
      )}
      <div className="modal__actions">
        <button type="button" className="button" disabled={removing} onClick={onClose}>
          Cancel
        </button>
        <button
          type="button"
          className={`button ${deleteData ? "button--danger" : "button--primary"}`}
          disabled={removing}
          onClick={() => void confirm()}
        >
          {removing ? "Uninstalling…" : deleteData ? "Uninstall and delete data" : "Uninstall, keep data"}
        </button>
      </div>
    </Modal>
  );
}

function DataChoice({
  label,
  hint,
  danger = false,
  autoFocus = false,
  checked,
  onChoose,
}: {
  label: string;
  hint: string;
  danger?: boolean;
  autoFocus?: boolean;
  checked: boolean;
  onChoose: () => void;
}) {
  const id = useId();
  return (
    <div className={`choice ${danger ? "choice--danger" : ""}`}>
      <input
        type="radio"
        id={id}
        name="uninstall-data"
        aria-describedby={`${id}-hint`}
        data-autofocus={autoFocus || undefined}
        checked={checked}
        onChange={onChoose}
      />
      <label htmlFor={id}>{label}</label>
      <p id={`${id}-hint`}>{hint}</p>
    </div>
  );
}
