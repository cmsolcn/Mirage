import { render } from "solid-js/web";
import App from "./App";
import "./style.css";
import "./styles/tokens.css";
import "./styles/ui.css";
import "./styles/polish.css";
import "./styles/shell.css";

const root = document.getElementById("root");
if (root) {
  render(() => <App />, root);
}
