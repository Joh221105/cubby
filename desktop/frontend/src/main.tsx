import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import "./styles.css";

// macOS draws its window buttons over the top of the sidebar; other systems
// have a title bar of their own, so the space for them isn't needed there.
document.documentElement.dataset.platform = /Mac/i.test(navigator.platform) ? "mac" : "other";

const root = document.getElementById("root");
if (!root) {
  throw new Error("index.html is missing #root");
}

createRoot(root).render(
  <StrictMode>
    <App />
  </StrictMode>,
);
