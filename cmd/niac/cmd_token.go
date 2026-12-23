// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/tokenfile"
	"github.com/MustardSeedNetworks/niac-go/internal/updatepolicy"
)

func addTokenCommand(root *cobra.Command) {
	var file string
	cmd := &cobra.Command{
		Use:   "token",
		Short: "Manage API tokens for scripts",
		Long: `Manage the API tokens scripts and other programs sign in to the daemon with.

The token file holds the name, scope and SHA-256 digest of each token, never the
token itself. 'niac token create' prints a new token once: keep it where the
script reads it, because NIAC cannot show it again.

Scopes: read-only sees every page without the credentials on it, read-write
also changes scenarios and runs them, admin also replaces the configuration and
the library.

The file is the one --token-file names, else NIAC_API_TOKEN_FILE, else the one
the daemon on this host uses if it is directly in its data directory. The daemon
applies a change within seconds, without a restart. It refuses a file other
accounts can read or write.`,
		Example: `  # Make a token that can only read
  sudo niac token create --name dashboard --scope read-only

  # See which tokens there are
  sudo niac token list

  # Stop accepting one
  sudo niac token revoke --name dashboard`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.PersistentFlags().StringVar(&file, "token-file", "", "Token file to use (default: the daemon's)")
	cmd.AddCommand(newTokenCreateCmd(&file), newTokenHashCmd(&file), newTokenListCmd(&file), newTokenRevokeCmd(&file))
	root.AddCommand(cmd)
}

// tokenFilePath finds the token file a command works on.
func tokenFilePath(flag string) (string, error) {
	path := cmp.Or(flag, os.Getenv("NIAC_API_TOKEN_FILE"), updatepolicy.RecordedTokenFile(adminDataDir()))
	if path == "" {
		return "", errors.New("no token file is known: name it with --token-file, and start the daemon with " +
			"the same path in --token-file or NIAC_API_TOKEN_FILE")
	}

	return path, nil
}

// errChangeAtRisk says that a change was saved, but may not last.
var errChangeAtRisk = errors.New("the change was saved, but an update began at the same time and may undo it: " +
	"when the update has finished, look at `niac token list` and make the change again if it is gone")

// editTokenFile changes the token file a command works on and returns its path.
// In a data directory with an unfinished update it changes nothing: undoing the
// update would undo it too. It takes no instance lock, because the daemon holds
// that one and reads a changed file while it runs. So an update can begin during
// the change, and it looks again afterwards.
func editTokenFile(flag string, edit func(path string, file *tokenfile.File) error) (string, error) {
	path, err := tokenFilePath(flag)
	if err != nil {
		return "", err
	}
	dataDir, inside, err := dataDirOf(path)
	if err != nil {
		return "", err
	}
	if inside {
		if err = checkUpdateFinished(dataDir); err != nil {
			return "", err
		}
	}
	if err = tokenfile.EditFile(path, func(file *tokenfile.File) error { return edit(path, file) }); err != nil {
		return "", err
	}
	if inside && checkUpdateFinished(dataDir) != nil {
		return path, errChangeAtRisk
	}

	return path, nil
}

// addToFile puts one entry in the token file.
func addToFile(flag string, entry tokenfile.Entry) (string, error) {
	return editTokenFile(flag, func(_ string, file *tokenfile.File) error { return file.Add(entry) })
}

func addTokenFlags(cmd *cobra.Command, name, scope *string) {
	cmd.Flags().StringVar(name, "name", "", "Name to know the token by: letters, digits, dots, dashes, underscores")
	cmd.Flags().StringVar(scope, "scope", "", `What it may do: "read-only", "read-write" or "admin"`)
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("scope")
}

func newTokenCreateCmd(file *string) *cobra.Command {
	var name, scope string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Make a token, print it once and add it to the token file",
		Long: `Make a random token, add its digest to the token file and print the token.
It is printed this once: NIAC keeps only the digest.`,
		Example: `  sudo niac token create --name backup-script --scope read-write`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			token := tokenfile.NewToken()
			entry, err := tokenfile.NewEntry(name, token, scope)
			if err != nil {
				return err
			}
			// A token that was saved is shown even then: nothing shows it later.
			path, saveErr := addToFile(*file, entry)
			if saveErr != nil && !errors.Is(saveErr, errChangeAtRisk) {
				return saveErr
			}
			_, _ = fmt.Fprintf(cmd.ErrOrStderr(),
				"Added %q (%s) to %s. This is the only time the token is shown:\n", name, scope, path)
			_, err = fmt.Fprintln(cmd.OutOrStdout(), token)

			return errors.Join(saveErr, err)
		},
	}
	addTokenFlags(cmd, &name, &scope)

	return cmd
}

func newTokenHashCmd(file *string) *cobra.Command {
	var (
		name, scope string
		save        bool
	)
	cmd := &cobra.Command{
		Use:   "hash",
		Short: "Turn an existing token into a token file entry",
		Long: `Read a token from the first line of standard input and print the entry the
token file holds for it. With --save, put the entry in the token file instead.

Use it to keep a token that scripts already have. --save replaces an entry for
the same token in the format of earlier releases, which held the token itself,
so the scripts go on working. A token of fewer than 32 characters is refused:
make a new one with 'niac token create'. The token is never taken from the command line,
where other accounts could see it.`,
		Example: `  # Keep a token scripts already use
  sudo niac token hash --name backup-script --scope read-write --save < token.txt`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			token, err := firstLine(cmd.InOrStdin())
			if err != nil {
				return err
			}
			entry, err := tokenfile.NewEntry(name, token, scope)
			if err != nil {
				return err
			}
			if save {
				path, saveErr := addToFile(*file, entry)
				if saveErr != nil {
					return saveErr
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Saved %q (%s) in %s.\n", name, scope, path)

				return err
			}
			out, err := json.Marshal(entry)
			if err != nil {
				return fmt.Errorf("encode the entry: %w", err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), string(out))

			return err
		},
	}
	addTokenFlags(cmd, &name, &scope)
	cmd.Flags().BoolVar(&save, "save", false, "Put the entry in the token file")

	return cmd
}

// tokenColumnGap separates the columns `niac token list` prints.
const tokenColumnGap = 2

// maxTokenLine is far above any token.
const maxTokenLine = 4096

func firstLine(in io.Reader) (string, error) {
	line, err := bufio.NewReader(io.LimitReader(in, maxTokenLine)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read the token: %w", err)
	}
	if line = strings.TrimSpace(line); line == "" {
		return "", errors.New("standard input holds no token")
	}

	return line, nil
}

func newTokenListCmd(file *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List the tokens in the token file by name and scope",
		Long: `List the tokens in the token file by name and scope, and whether the daemon
accepts each one. The tokens themselves are not in the file.`,
		Example: `  sudo niac token list`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			path, err := tokenFilePath(*file)
			if err != nil {
				return err
			}
			held, err := tokenfile.ReadFile(path)
			if err != nil {
				return err
			}
			table := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, tokenColumnGap, ' ', 0)
			_, _ = fmt.Fprintln(table, "NAME\tSCOPE\tSTATUS")
			for _, entry := range held.Tokens {
				status := "accepted"
				if entry.Old() {
					status = "not accepted: earlier format, convert it with `niac token hash --save`"
				}
				_, _ = fmt.Fprintf(table, "%s\t%s\t%s\n", cmp.Or(entry.Name, "(no name)"),
					cmp.Or(entry.Scope, "read-write"), status)
			}

			return table.Flush()
		},
	}
}

func newTokenRevokeCmd(file *string) *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "revoke",
		Short: "Remove a token from the token file",
		Long: `Remove a token from the token file. The daemon stops accepting it within
seconds, without a restart.`,
		Example: `  sudo niac token revoke --name backup-script`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := editTokenFile(*file, func(path string, held *tokenfile.File) error {
				if !held.Revoke(name) {
					return fmt.Errorf("%s has no token named %q; `niac token list` shows the names", path, name)
				}
				return nil
			})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Revoked %q. The daemon stops accepting it within seconds.\n", name)

			return err
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Name of the token to remove")
	_ = cmd.MarkFlagRequired("name")

	return cmd
}
