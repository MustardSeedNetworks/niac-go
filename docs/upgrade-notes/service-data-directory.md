- **Linux, if you gave the niac service a `NIAC_LIBRARY_ROOT` or `HOME` of its own:** the service no longer starts with another data directory than the package's, because an update would copy and restore the wrong one. The installation says so, and changes nothing in your directory. Your data stays where it is. To go on using it:
  1. Stop the service: `sudo systemctl stop niac`.
  2. Look at the message in `journalctl -u niac -n 20`: it names your directory and the package's. If the package's is `/var/lib/niac`, copy over what yours does not have, such as the certificates and the run history: `sudo cp -an /var/lib/niac/. /your/directory/`. Then make yours appear at the package's: mount its disk there, or bind the directory with `sudo mount --bind /your/directory /package/directory`. Add it to `/etc/fstab`, so that it is there after a restart too.
  3. Remove the setting from the file you made with `sudo systemctl edit niac`.
  4. Start the service: `sudo systemctl start niac`.
