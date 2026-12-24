// Written by gragas-generate from contract/consumers/explorer.json; edits are lost, so edit the source and run task gen.

/** The fields of each document the explorer reads, by document. */
export const explorerReads = {
  changelog: [
    "contract",
    "releases[].version",
    "releases[].release_note",
    "releases[].entries[].sentence",
    "releases[].entries[].consumer_action",
  ],
} as const;
