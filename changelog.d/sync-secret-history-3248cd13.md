### Security
- Sync now checks outgoing Git commits for secrets, even when the file was cleaned up or removed before syncing. It checks the branch at the actual push destination, including when Git has a separate push URL.
