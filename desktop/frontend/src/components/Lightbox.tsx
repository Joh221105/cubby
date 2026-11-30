import { useEffect } from "react";

/** A screenshot at full size; arrow keys move between them, Escape closes. */
export function Lightbox({
  urls,
  index,
  onChange,
  onClose,
}: {
  urls: string[];
  index: number;
  onChange: (index: number) => void;
  onClose: () => void;
}) {
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        onClose();
      } else if (event.key === "ArrowRight") {
        onChange((index + 1) % urls.length);
      } else if (event.key === "ArrowLeft") {
        onChange((index - 1 + urls.length) % urls.length);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [index, urls.length, onChange, onClose]);

  return (
    <div className="lightbox" role="dialog" aria-modal="true" aria-label="Screenshot" onClick={onClose}>
      <img src={urls[index]} alt={`Screenshot ${index + 1} of ${urls.length}`} />
    </div>
  );
}
