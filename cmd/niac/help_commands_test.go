package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/templates"
)

// helpText is one text a user reads. typed is a command line; anything else is a
// sentence that may name commands.
type helpText struct {
	where string
	text  string
	typed bool
	// about is the command that the entry describes, if it describes one.
	about string
}

// TestHelpNamesOnlyCommandsThatExist checks every niac command and option in the
// web help, the translations and the command line's own texts against the command
// tree, so that renaming one turns this red.
func TestHelpNamesOnlyCommandsThatExist(t *testing.T) {
	texts := slices.Concat(webHelpTexts(t), localeTexts(t), commandLineTexts(), printedTexts(t))
	checked := 0
	for _, text := range texts {
		commands := namedCommands(text)
		checked += len(commands)
		for _, args := range commands {
			if err := checkCommand(args, text.typed); err != nil {
				t.Errorf("%s: niac %s: %v", text.where, strings.Join(args, " "), err)
			}
		}
		for _, flag := range looseFlags(text) {
			if !flagExists(flag, text.about, commands) {
				t.Errorf("%s: no such option: %s", text.where, flag)
			}
		}
	}
	if checked < 200 {
		t.Errorf("only %d commands found; the texts are no longer read", checked)
	}
}

func TestHelpCommandCheckFindsMistakes(t *testing.T) {
	for _, line := range []string{
		"niac nothing", "niac config nothing", "niac logs", "niac validate --nothing a.yaml",
		"niac validate a.yaml b.yaml", "niac sanitize a.walk > b.walk", "sudo niac dump -o a.pcap",
		"niac status | niac nothing", "niac scenario use nothing a.yaml", "X=$(date) niac nothing",
		"niac simulation start hospital -i en0", "niac simulation start nothing", "niac content install",
	} {
		failed := false
		for _, args := range namedCommands(helpText{text: line, typed: true}) {
			failed = failed || checkCommand(args, true) != nil
		}
		if !failed {
			t.Errorf("%q passed", line)
		}
	}
	for _, sentence := range []string{
		"Run `niac nothing`.", "Run niac config nothing.", "Run <code>niac nothing</code>.", `Run "niac nothing".`,
	} {
		commands := namedCommands(helpText{text: sentence})
		if len(commands) != 1 || checkCommand(commands[0], false) == nil {
			t.Errorf("%q passed: %q", sentence, commands)
		}
	}
	if flagExists("--nothing", "", nil) || flagExists("--strict", "niac validate", nil) {
		t.Error("an option that does not exist passed")
	}
}

func checkCommand(args []string, typed bool) error {
	if len(args) > 0 && args[0] == "service" && runtime.GOOS != "windows" {
		return nil // The command exists on Windows only, where this test runs too.
	}
	root := buildDocsRoot()
	command, rest, err := root.Find(args)
	if err != nil {
		return err
	}
	if err = command.ParseFlags(rest); err != nil {
		if !typed && strings.HasPrefix(err.Error(), "flag needs an argument") {
			return nil
		}
		return err
	}
	if err = command.ValidateRequiredFlags(); typed && err != nil {
		return err
	}
	positional := command.Flags().Args()
	if command.HasSubCommands() && len(positional) > 0 {
		return fmt.Errorf("no such subcommand: %s", positional[0])
	}
	if !typed && len(positional) == 0 {
		return nil
	}
	if typed && !command.Runnable() {
		return errors.New("only prints its help")
	}
	if err = command.ValidateArgs(positional); err != nil {
		return err
	}
	return checkScenarioName(command, positional)
}

// checkScenarioName looks up the scenario or pack that an example names, which
// the command does only when it runs. A pack starts only on one of its attachments.
func checkScenarioName(command *cobra.Command, positional []string) error {
	if len(positional) == 0 || strings.ContainsAny(positional[0], "<%") {
		return nil
	}
	var err error
	switch command.CommandPath() {
	case "niac scenario use", "niac scenario show", "niac scenario apply":
		_, err = templates.Get(positional[0])
	case "niac scenario generate":
		_, err = findScenarioPack(positional[0])
	case "niac simulation start", "niac simulation preflight":
		if _, unknown := findScenarioPack(positional[0]); unknown != nil {
			_, err = templates.Get(positional[0])
		} else if !command.Flags().Changed("attachment") {
			err = errors.New("a pack needs --attachment")
		}
	}
	return err
}

// flagExists reports whether flag belongs to the command that the entry is about
// or to one that the same text names. A text outside such an entry may mean any.
func flagExists(flag, about string, commands [][]string) bool {
	found := false
	root := buildDocsRoot()
	look := func(c *cobra.Command) {
		c.InitDefaultHelpFlag()
		if name, long := strings.CutPrefix(flag, "--"); long {
			found = found || c.Flag(name) != nil || c.DisableFlagParsing && strings.Contains(c.Use, flag)
		} else {
			found = found || c.Flags().ShorthandLookup(flag[1:]) != nil
		}
	}
	if about == "" {
		walkCommands(root, look)
		return found
	}
	for _, args := range append(slices.Clone(commands), strings.Fields(about)[1:]) {
		if command, _, err := root.Find(args); err == nil {
			look(command)
		}
	}
	return found
}

var (
	quotedCode   = regexp.MustCompile("`([^`]+)`|<code>(.+?)</code>|[\"“']((?:sudo )?niac [^\"”']+)[\"”']")
	plainNiac    = regexp.MustCompile(`(?:^|[^\w./-])niac ((?:(?:--?)?[a-z][\w-]*(?: |\b))+)`)
	commandEnd   = regexp.MustCompile(`&&|\|\||[|;\n]`)
	substitution = regexp.MustCompile(`\$\([^()]*\)`)
	redirection  = regexp.MustCompile(`(?:\s\d?(?:>>?|<)\s*[^\s>]+)+(?:\s|$)`)
	comment      = regexp.MustCompile(`(?:^|\s)#.*`)
	assignment   = regexp.MustCompile(`^\w+=\S*$`)
	word         = regexp.MustCompile(`"[^"]*"|'[^']*'|\S+`)
	looseFlag    = regexp.MustCompile(`(?:^|[^\w-])(--[a-z][\w-]*)`)
)

// namedCommands returns the arguments of every niac command in text.
func namedCommands(text helpText) [][]string {
	if text.typed {
		return shellCommands(text.text)
	}
	var found [][]string
	rest := quotedCode.ReplaceAllStringFunc(strings.ReplaceAll(text.text, "\n", " "), func(code string) string {
		for _, group := range quotedCode.FindStringSubmatch(code)[1:] {
			found = append(found, shellCommands(group)...)
		}
		return " . "
	})
	for _, match := range plainNiac.FindAllStringSubmatch(rest, -1) {
		found = append(found, leadingCommand(strings.Fields(match[1])))
	}
	return found
}

// leadingCommand cuts the words of a sentence after the command in it: a word is
// part of it while a subcommand can still follow, and an option always is.
func leadingCommand(words []string) []string {
	command, options := buildDocsRoot(), false
	for i, name := range words {
		if strings.HasPrefix(name, "-") {
			options = true
			continue
		}
		if options || !command.HasSubCommands() {
			return words[:i]
		}
		next, _, err := command.Find([]string{name})
		if err != nil || next == command {
			return words[:i+1]
		}
		command = next
	}
	return words
}

func shellCommands(script string) [][]string {
	var found [][]string
	script = redirection.ReplaceAllString(comment.ReplaceAllString(strings.ReplaceAll(script, "\n", " \n"), ""), " ")
	script = substitution.ReplaceAllStringFunc(script, func(inner string) string {
		found = append(found, shellCommands(inner[2:len(inner)-1])...)
		return "x"
	})
	for _, simple := range commandEnd.Split(script, -1) {
		words := word.FindAllString(simple, -1)
		for i, w := range words {
			words[i] = strings.Trim(w, `"'`)
		}
		for len(words) > 0 && (slices.Contains([]string{"sudo", "if", "export"}, words[0]) || assignment.MatchString(words[0])) {
			words = words[1:]
		}
		if len(words) > 1 && words[0] == "niac" {
			found = append(found, words[1:])
		}
	}
	return found
}

// looseFlags returns the options that a sentence names outside a command.
func looseFlags(text helpText) []string {
	if text.typed {
		return nil
	}
	rest := quotedCode.ReplaceAllStringFunc(text.text, func(code string) string {
		if len(strings.Fields(code)) > 1 && !strings.Contains(code, "`-") {
			return " "
		}
		return code
	})
	var flags []string
	for _, match := range looseFlag.FindAllStringSubmatch(substitution.ReplaceAllString(plainNiac.ReplaceAllString(rest, " "), " "), -1) {
		flags = append(flags, match[1])
	}
	return flags
}

const (
	singleQuoted = `'(?:\\.|[^'\\])*'`
	doubleQuoted = `"(?:\\.|[^"\\])*"`
	templateText = "`(?:\\\\.|[^`\\\\])*`"
)

// tsText matches a comment, or a text with the property it is the value of.
var tsText = regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/|(?:(\w+):\s*)?(` +
	singleQuoted + `|` + doubleQuoted + `|` + templateText + `)`)

// webHelpTexts reads the English help page, whose texts are not translated.
func webHelpTexts(t *testing.T) []helpText {
	t.Helper()
	var texts []helpText
	source := repoFile(t, "ui/src/data/help-content.ts")
	about := ""
	for _, at := range tsText.FindAllStringSubmatchIndex(source, -1) {
		group := func(i int) string {
			if at[2*i] < 0 {
				return ""
			}
			return source[at[2*i]:at[2*i+1]]
		}
		key, literal := group(1), group(2)
		if literal == "" {
			continue
		}
		text := strings.NewReplacer("\\`", "`", `\'`, "'", `\n`, "\n", `\\`, `\`).Replace(literal[1 : len(literal)-1])
		switch {
		case key == "id":
			about = ""
		case key == "name" && strings.HasPrefix(text, "niac "):
			about = text
		}
		where := fmt.Sprintf("help-content.ts:%d", 1+strings.Count(source[:at[0]], "\n"))
		texts = append(texts, helpText{
			where: where, text: text, about: about,
			typed: key == "command" || key == "example" && !strings.HasPrefix(text, "-"),
		})
	}
	return texts
}

// localeTexts reads every translated text, in every language.
func localeTexts(t *testing.T) []helpText {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "i18n", "locales", "*", "*.json"))
	if err != nil || len(files) < 4 {
		t.Fatalf("locale files: %v, %v", files, err)
	}
	var texts []helpText
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		if readErr != nil {
			t.Fatal(readErr)
		}
		var tree any
		if err = json.Unmarshal(data, &tree); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		where := filepath.Base(filepath.Dir(file)) + "/" + filepath.Base(file)
		texts = appendJSONTexts(texts, where, tree)
	}
	return texts
}

func appendJSONTexts(texts []helpText, where string, value any) []helpText {
	switch value := value.(type) {
	case string:
		return append(texts, helpText{where: where, text: value})
	case []any:
		for i, item := range value {
			texts = appendJSONTexts(texts, where+"."+strconv.Itoa(i), item)
		}
	case map[string]any:
		for key, item := range value {
			texts = appendJSONTexts(texts, where+"."+key, item)
		}
	}
	return texts
}

// commandLineTexts reads what --help prints.
func commandLineTexts() []helpText {
	var texts []helpText
	walkCommands(buildDocsRoot(), func(c *cobra.Command) {
		texts = append(texts,
			helpText{where: c.CommandPath() + " examples", text: c.Example, typed: true},
			helpText{where: c.CommandPath() + " help", text: c.Short + "\n" + c.Long})
	})
	return texts
}

// printedTexts reads the texts in this package's code that begin with a command,
// such as the next steps that a wizard prints.
func printedTexts(t *testing.T) []helpText {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var texts []helpText
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		set := token.NewFileSet()
		parsed, parseErr := parser.ParseFile(set, file, nil, 0)
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			text, _ := strconv.Unquote(literal.Value)
			if strings.HasPrefix(strings.TrimPrefix(strings.TrimSpace(text), "sudo "), "niac ") {
				texts = append(texts, helpText{where: set.Position(literal.Pos()).String(), text: text})
			}
			return true
		})
	}
	return texts
}
