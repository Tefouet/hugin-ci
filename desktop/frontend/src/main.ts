import { Window } from "@wailsio/runtime";

Window.Name().then((name) => {
  document.title = name;
  document.getElementById("app-name")!.textContent = name;
});
