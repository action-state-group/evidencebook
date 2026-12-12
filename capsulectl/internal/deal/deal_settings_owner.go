package deal

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	cli "github.com/action-state-group/capsule-cli/cli"
)

// shOwnerFile names, in a settings directory, the one deal database the
// History card settings beside it belong to (evidencebook#1608). The settings
// sit in the database's directory while the writer lock is per database file,
// so two databases in one directory would share the files under different
// locks; the first settings write claims the directory, and any other database
// is refused from then on.
const shOwnerFile = "standard-history-owner"

// shDatabaseName is p's database as the owner file records it: the file's name
// alone, so a directory that is moved, renamed, linked or remounted keeps its
// owner.
func shDatabaseName(p cli.Profile) string {
	return filepath.Base(p.Connection.Database)
}

// errSHOwner is the refusal of a database whose settings directory another
// database owns.
func errSHOwner(dir, owner string) error {
	return cli.InputError("The History card settings in " + dir + " belong to another deal database, " + filepath.Join(dir, owner) +
		". One directory holds one deal store's settings, so give this profile's database its own directory. " +
		"If " + filepath.Join(dir, owner) + " no longer exists, remove " + filepath.Join(dir, shOwnerFile) + " and run the command again.")
}

// checkSHOwner refuses p when its settings directory is owned by another
// database whose file still exists. A directory with no owner file is not refused (claimSHOwner makes
// the claim, at the first settings write), so a store from before the owner
// file keeps working.
func checkSHOwner(p cli.Profile) error {
	_, err := shOwnerDir(p, false)
	return err
}

// shOwnerDir returns p's settings directory after the owner check; with claim,
// a directory nobody owns is claimed for p's database first. The claim is one
// whole file published without replacing (a lost race rereads the winner), so a
// refusal leaves every settings file as it was.
func shOwnerDir(p cli.Profile, claim bool) (string, error) {
	dir, err := shDir(p)
	if err != nil {
		return "", err
	}
	db := shDatabaseName(p)
	path := filepath.Join(dir, shOwnerFile)
	for range 2 {
		raw, err := readSetting(path)
		if err == nil {
			owner := strings.TrimSpace(string(raw))
			if owner == db {
				return dir, nil
			}
			// An owner whose database is gone (moved out, renamed or deleted)
			// leaves the directory to its next writer; a read refuses nothing.
			_, e := os.Lstat(filepath.Join(dir, owner))
			if owner != "" && !errors.Is(e, os.ErrNotExist) {
				if e != nil {
					return "", e
				}
				return "", errSHOwner(dir, owner)
			}
			if !claim {
				return dir, nil
			}
			if err = cli.AtomicFile(path, []byte(db+"\n"), true); err != nil {
				return "", err
			}
			return dir, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		if !claim {
			return dir, nil
		}
		if err = cli.AtomicFile(path, []byte(db+"\n"), false); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	return "", errSHOwner(dir, "(unreadable)")
}
