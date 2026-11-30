import { useEffect, useRef } from "react";
import type { Review } from "../library/types";
import { networkLabels } from "../library/view";
import { VisibilityBadge } from "./badges";
import { DiagnosticList } from "./DiagnosticList";

/** Who publishes the app and everything it will run, in order. */
export function ReviewDetails({ review }: { review: Review }) {
  // Reading starts at the top. Nothing happens if Enter is pressed here.
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => heading.current?.focus(), []);

  return (
    <div className="review">
      <header className="review__head">
        <div>
          <h3 ref={heading} tabIndex={-1}>
            {review.name} <span className="review__version">{review.version}</span>
          </h3>
          {review.summary && <p>{review.summary}</p>}
        </div>
        {review.update && review.fromVersion && <span className="review__from">from {review.fromVersion}</span>}
      </header>

      {review.changes.length > 0 && (
        <section className="review__changes" aria-label="What changes">
          <h4>What changes</h4>
          <ul>
            {review.changes.map((change) => (
              <li key={change}>{change}</li>
            ))}
          </ul>
        </section>
      )}

      <dl className="review__facts">
        {review.source === "file" ? (
          <>
            <dt>File</dt>
            <dd>{review.file}</dd>
            <dt>Publisher</dt>
            <dd>
              <span className="unsigned">Unknown</span>
              <span className="details__sub">
                .cubby files aren't signed, so Cubby can't tell who made this one. Only install files from people you trust.
              </span>
            </dd>
          </>
        ) : (
          <>
            <dt>Publisher</dt>
            <dd>
              {review.publisher} <span className="details__sub">verified by GitHub as the repository owner</span>
            </dd>
            <dt>Repository</dt>
            <dd>
              github.com/{review.repo} <VisibilityBadge isPrivate={review.private} />
              <span className="details__sub">
                {review.ref} · commit {review.commit.slice(0, 7)}
              </span>
            </dd>
          </>
        )}
        <dt>Runtime</dt>
        <dd>{review.runtime}</dd>
        <dt>Network</dt>
        <dd>{networkLabels[review.network]}</dd>
      </dl>

      <section aria-label="Commands">
        <h4>Runs on setup</h4>
        {review.setup.length > 0 ? (
          <ol className="review__commands">
            {review.setup.map((step) => (
              <li key={step}>
                <code>{step}</code>
              </li>
            ))}
          </ol>
        ) : (
          <p className="review__none">Nothing; there's no setup step.</p>
        )}
        <h4>Runs on launch</h4>
        <code className="review__command">{review.launch}</code>
        {review.env.length > 0 && (
          <>
            <h4>Environment</h4>
            <ul className="review__commands">
              {review.env.map((v) => (
                <li key={v}>
                  <code>{v}</code>
                </li>
              ))}
            </ul>
          </>
        )}
      </section>

      <DiagnosticList diagnostics={review.warnings} />
    </div>
  );
}
