### Fixed
- Lodge now stops and names files that Git would leave out when keeping a file, saving edits, or creating or bringing a setup. Dry runs show the same refusal. Adjust your Git ignore rules to allow those files, then try again.
  Apply and Setup also refuse a refresh that would write an ignored, untracked generated file; unchanged generated files do not block a refresh or a home repair.
