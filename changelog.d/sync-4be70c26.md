### Added
- `lodge sync` brings the changes of your other computers to this one and sends yours; the first time, `lodge sync --to <address>` puts your setup into an empty Git repo that you made for it.
- When two computers both changed the setup, `lodge sync` puts the changes together, and stops without changing anything when both changed the same thing in two ways.
- `lodge sync` scans the files it sends for secrets, and does not start while a file of yours has edits that are not saved.
- `lodge status` lists the changes that are not sent yet.
