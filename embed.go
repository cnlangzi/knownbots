package knownbots

import (
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

//go:embed bots/conf.d/*.yaml
var embeddedBots embed.FS

// embeddedFS is the filesystem the embedded definitions are read from.
//
// The tests of the package replace it with a filesystem that holds a broken
// definition, to prove that a broken embedded definition is fatal.
var embeddedFS fs.FS = embeddedBots

// loadEmbedded loads all built-in bot configurations from the embedded filesystem.
func loadEmbedded() (map[string]*Bot, error) {
	return loadEmbeddedFS(embeddedFS)
}

// loadEmbeddedFS loads the bot definitions of a filesystem.
//
// A malformed **or incomplete** embedded definition is **fatal**: it is a
// regression in the repository that holds the definition, not an operator
// error, and it must never reach production silently. Skipping it would drop
// the bot from the registry — its traffic would stop being recognised, and
// nothing on the running host would say so.
func loadEmbeddedFS(fsys fs.FS) (map[string]*Bot, error) {
	bots := make(map[string]*Bot)

	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".yaml" {
			return nil
		}

		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}

		bot, err := buildBot(data, path)
		if err != nil {
			return fmt.Errorf("embedded bot config %s is broken: %w", path, err)
		}
		if bot == nil {
			return fmt.Errorf("embedded bot config %s is incomplete", path)
		}

		bots[bot.Name] = bot
		return nil
	})

	if err != nil {
		return nil, err
	}

	return bots, nil
}
