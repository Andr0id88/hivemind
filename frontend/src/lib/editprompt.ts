// Open a saved prompt's file in the user's editor (nvim by default): a new
// window in the workspace, focused, with the prompt dialogs closed. The
// folder watcher brings the saved file back into the app.
import { terminals } from "./terminals.svelte";
import { go } from "./keys/global";
import { openInEditor } from "./api/prompts";

export async function editInEditor(id: string): Promise<void> {
  await terminals.workspace(); // the editor's window goes in the workspace session
  const pane = await openInEditor(id);
  go("terminals"); // closes the prompt dialogs too
  await terminals.selectPane(pane);
}
