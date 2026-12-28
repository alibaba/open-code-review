// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 alibaba/open-code-review Contributors

export type QuickStartMode = 'agent' | 'cli';

// Shared by the reader and search so a hit opens the panel containing the match.
export function splitQuickStart(body: string) {
  const [intro, steps] = body.split('<!-- agent -->');
  if (!steps) return null;
  const [agent, cli] = steps.split('<!-- cli -->');
  if (!cli) return null;
  return { intro: intro.trim(), agent: agent.trim(), cli: cli.trim() };
}
