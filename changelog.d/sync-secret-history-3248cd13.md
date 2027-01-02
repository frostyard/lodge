### Security
- Sync now checks files in outgoing commits for secrets, even when the file was cleaned up or removed before syncing. It checks the branch at the actual push destination, including when Git has a separate push URL. Sync refuses multiple push addresses or a push address Git rewrites to a different address when reading it.
