- **Linux, if you gave the niac service a `NIAC_LIBRARY_ROOT` or `HOME` of its own:** the service no longer starts with another data directory than the package's, because an update would copy and restore the wrong one. The installation says so, and changes nothing in your directory. Your data stays where it is. To go on using it:
  1. Stop the service: `sudo systemctl stop niac`.
  2. Look at the message in `journalctl -u niac -n 20`: it names your directory and the package's. If the package's is `/var/lib/niac`, copy over what yours does not have, such as the certificates and the run history: `sudo cp -an /var/lib/niac/. /your/directory/`. Then make yours appear at the package's: mount its disk there, or bind the directory with `sudo mount --bind /your/directory /package/directory`. For a bind, add the line `/your/directory /package/directory none bind 0 0` to `/etc/fstab`, so that it is there after a restart too.
  3. Remove the setting from the file you made with `sudo systemctl edit niac`.
  4. Start the service: `sudo systemctl start niac`.

  **Automatic updates fail until you have done this.** The service goes back to the release before and keeps running on your directory. Then the next scheduled run closes the failed update, and the one after it installs this release.
- **macOS, if you gave the niac service a `NIAC_LIBRARY_ROOT` or `HOME` of its own in `/Library/LaunchDaemons/com.niac.plist`:** the package writes that file anew at every update, so your setting is gone after this one, and the service runs on `/usr/local/niac/.niac`. Your directory is left as it is. If you add the setting again, the service stops as soon as it starts and stays stopped; the reason is in `/usr/local/niac/logs/niac.error.log`. To go on with the data from your directory, with this release installed:
  1. Stop the service: `sudo launchctl bootout system/com.niac`.
  2. Remove the setting from the file, if you added it again.
  3. Copy over what your directory (the one that holds `library`) does not have: `sudo cp -an /usr/local/niac/.niac/. /your/directory/`.
  4. Put your directory's data in place: `sudo mv /usr/local/niac/.niac /usr/local/niac/.niac.before`, then `sudo cp -Rp /your/directory /usr/local/niac/.niac`.
  5. Start the service: `sudo launchctl bootstrap system /Library/LaunchDaemons/com.niac.plist`.
