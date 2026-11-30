import type { PromptView } from './api/prompts';
import type { Command } from './keys/commands.svelte';

/** Selection opens the existing review form; it never launches or pastes. */
export function promptCommands(prompts: PromptView[], select: (id: string) => void): Command[] {
  return prompts.filter(p => !p.broken).map(p => ({
    id: `prompt.saved.${p.id}`,
    title: `Saved prompt: ${p.name || p.id}`,
    group: 'Saved prompts',
    description: 'Review and choose where to use this prompt',
    run: () => select(p.id),
  }));
}
