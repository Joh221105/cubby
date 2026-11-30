/** Whether a GitHub repository is public or private. */
export function VisibilityBadge({ isPrivate }: { isPrivate: boolean }) {
  return (
    <span className={`visibility ${isPrivate ? "visibility--private" : ""}`}>
      {isPrivate ? (
        <>
          <LockIcon /> Private
        </>
      ) : (
        "Public"
      )}
    </span>
  );
}

export function LockIcon() {
  return (
    <svg className="lock-icon" viewBox="0 0 16 16" aria-hidden="true">
      <path d="M4.5 7V5a3.5 3.5 0 0 1 7 0v2h.5a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1zm1.5 0h4V5a2 2 0 0 0-4 0z" />
    </svg>
  );
}
