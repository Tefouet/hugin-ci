// The events hugin-ci can pass to act, in display order. Keep in step with
// workflows.ActEvents in the CLI.
export const actEvents = ["push", "pull_request", "workflow_dispatch"];

// The act events a workflow declares in its `on:` section. act runs no job for
// any other event, so the app offers only these.
export function runnableEvents(declared?: string[] | null): string[] {
  return actEvents.filter(name => declared?.includes(name));
}
