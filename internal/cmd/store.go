package cmd

import (
	"fmt"

	"github.com/yemresalcan/mr-ducksafe/internal/config"
	"github.com/yemresalcan/mr-ducksafe/internal/i18n"
	"github.com/yemresalcan/mr-ducksafe/internal/store"
)

// openStore opens the database chosen with --db, or the default one.
func openStore() (*store.SQLiteStore, error) {
	path := flagDBPath
	if path == "" {
		p, err := config.DBPath()
		if err != nil {
			return nil, err
		}
		path = p
	}
	st, err := store.OpenSQLite("file:" + path + "?_journal=WAL&_fk=1")
	if err != nil {
		return nil, fmt.Errorf(i18n.T("err.opendb"), err)
	}
	return st, nil
}
