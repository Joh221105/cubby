import type { Diagnostic } from "../library/types";

/** Problems in an app's cubby.toml, each with its line and a fix. */
export function DiagnosticList({ diagnostics }: { diagnostics: Diagnostic[] }) {
  if (diagnostics.length === 0) {
    return null;
  }
  return (
    <ul className="notice__diagnostics">
      {diagnostics.map((d, i) => (
        <li key={i} className={`diagnostic diagnostic--${d.severity}`}>
          <span className="diagnostic__where">{d.line > 0 ? `cubby.toml line ${d.line}` : "cubby.toml"}</span>
          <span>{d.message}</span>
          {d.fix && <span className="diagnostic__fix">Fix: {d.fix}</span>}
        </li>
      ))}
    </ul>
  );
}
