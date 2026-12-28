import { createRoot } from "react-dom/client";
import App from "./app/App";
import { loadSettings } from "./shared/settings";
import "./styles/index.css";
void loadSettings().then(() => {
  createRoot(document.getElementById("root")!).render(<App />);
});
