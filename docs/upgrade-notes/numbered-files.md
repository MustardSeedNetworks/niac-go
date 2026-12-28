- **Files from earlier versions:** NIAC now numbers its files and does not read those without a number. It starts, and these begin anew:
  - **Run history:** a new one begins. The old one is beside it, named `niac.db.unread-<time>`.
  - **API tokens in a token file (`--token-file` or `NIAC_API_TOKEN_FILE`):** tokens made with an earlier version stop working. Scripts that use them get the answer 401, and NIAC's log says that the file does not load. The file itself stays as it is. Move it away and make each token again, then give the new one to its script. On Linux:

    ```bash
    # The file is in NIAC's data folder
    sudo mv /var/lib/niac/.niac/tokens.json /var/lib/niac/.niac/tokens.json.old
    sudo niac token create --token-file /var/lib/niac/.niac/tokens.json --name backup-script --scope read-write

    # The file is in /etc: the service also has to be able to read the new one
    sudo mv /etc/niac/tokens.json /etc/niac/tokens.json.old
    sudo niac token create --token-file /etc/niac/tokens.json --name backup-script --scope read-write
    sudo chown niac:niac /etc/niac/tokens.json
    ```

    `niac token create` shows the token once. NIAC accepts it within seconds, without a restart.
  - **Alert settings:** no alerts are sent until you save them again. The old file is then kept beside the new one, named `alerts.json.unread-<time>`.
  - **Captured device profiles:** they are left out. The topology editor names their files in the library's `profiles` folder. Capture those devices again.
  - **Backups:** an old backup cannot be restored. Make a new one after the upgrade.
- **Run history outside the data directory (`--storage` or `NIAC_STORAGE_PATH`):** if the update is undone, the earlier version goes on with the new run history. To get the old runs back, stop NIAC and give `niac.db.unread-<time>` its old name.
