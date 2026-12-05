import { useState } from "react";
import type { Collection, LibraryApp } from "../library/types";
import type { AppPageActions } from "./AppPage";

/** The app's collections, with a way to add it to more. */
export function CollectionsPanel({
  app,
  collections,
  actions,
}: {
  app: LibraryApp;
  collections: Collection[];
  actions: AppPageActions;
}) {
  const [name, setName] = useState("");
  const add = () => {
    if (name.trim()) {
      actions.onAddToCollection(app, name.trim());
      setName("");
    }
  };
  const others = collections.filter((c) => !app.collections.includes(c.name));
  return (
    <section className="panel">
      <h2>Collections</h2>
      <ul className="chips">
        {collections
          .filter((c) => app.collections.includes(c.name))
          .map((c) => (
            <li key={c.id} className="chip">
              {c.name}
              <button
                type="button"
                className="chip__remove"
                aria-label={`Remove from ${c.name}`}
                onClick={() => actions.onRemoveFromCollection(app, c.id)}
              >
                ×
              </button>
            </li>
          ))}
        {app.collections.length === 0 && <li className="chips__empty">Not in any collection</li>}
      </ul>
      <div className="chips__add">
        <input
          list="collection-names"
          placeholder="Add to collection…"
          aria-label="Add to collection"
          value={name}
          onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => event.key === "Enter" && add()}
        />
        <datalist id="collection-names">
          {others.map((c) => (
            <option key={c.id} value={c.name} />
          ))}
        </datalist>
        <button type="button" onClick={add} disabled={!name.trim()}>
          Add
        </button>
      </div>
    </section>
  );
}
