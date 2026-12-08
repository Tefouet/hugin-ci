import type { RunDetail } from "../bindings/github.com/Tefouet/hugin-ci/desktop/services/models";

export async function historyRowState(id: string, shown: string, live: ReadonlyMap<string, string>,
  detail: (id: string) => PromiseLike<RunDetail>): Promise<string> {
  const state = live.get(id);
  if (shown === "running" && state !== "running") return (await detail(id)).Row.State;
  return state ?? shown;
}
