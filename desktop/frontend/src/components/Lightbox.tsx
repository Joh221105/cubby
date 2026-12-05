import { useRef, useState } from "react";
import { useModal } from "../dialog";

/** A screenshot at full size; arrow keys move between them, Escape closes. */
export function Lightbox({ urls, start, onClose }: { urls: string[]; start: number; onClose: () => void }) {
  const dialog = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(start);
  useModal(dialog, {
    onClose,
    onKey: (event) => {
      if (event.key === "ArrowRight") {
        setIndex((index + 1) % urls.length);
      } else if (event.key === "ArrowLeft") {
        setIndex((index - 1 + urls.length) % urls.length);
      }
    },
  });

  return (
    <div ref={dialog} className="lightbox" role="dialog" aria-modal="true" aria-label="Screenshot" tabIndex={-1} onClick={onClose}>
      <img src={urls[index]} alt={`Screenshot ${index + 1} of ${urls.length}`} />
    </div>
  );
}
