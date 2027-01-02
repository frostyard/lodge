### Fixed
- Lodge now stops and names files that Git would leave out when keeping a file, saving edits, or creating or bringing a setup. Dry runs show the same refusal. Adjust your Git ignore rules to allow those files, then try again.
- Apply and Setup refuse a refresh that would write an ignored, untracked generated file. An unchanged ignored generated file does not, by itself, block a refresh or a home repair.
- Lodge also names the file and stops if Git ignore rules would keep a generated file out of the setup commit when you install or remove a tool or change Git settings.
