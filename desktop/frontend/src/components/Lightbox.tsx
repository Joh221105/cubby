import { useRef, useState } from "react";
import { useModal, useSettled } from "../dialog";

/** A screenshot at full size; arrow keys move between them, Escape closes. */
export function Lightbox({ urls, start, onClose }: { urls: string[]; start: number; onClose: () => void }) {
  const dialog = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(start);
  const settled = useSettled(); // the second click of a double click that opened it doesn't close it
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
    <div ref={dialog} className="lightbox" role="dialog" aria-modal="true" aria-label="Screenshot" tabIndex={-1} onClick={settled ? onClose : undefined}>
      <img src={urls[index]} alt={`Screenshot ${index + 1} of ${urls.length}`} />
    </div>
  );
}
