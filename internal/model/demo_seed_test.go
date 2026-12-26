package model

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vincentchyu/sonic-lens/internal/model/seed"
)

func TestParseSeedSQLStatements_DeveloperTop10(t *testing.T) {
	stmts := parseSeedSQLStatements(seed.DeveloperTop10SQL)
	require.NotEmpty(t, stmts)
	require.Contains(t, stmts[0], "INSERT IGNORE INTO")
}

func TestSeedDeveloperTop10IfEmpty_SkipsNonEmptyDB(t *testing.T) {
	restore := setupAdminTestSchema(t)
	defer restore()

	db := GetDB()
	require.NoError(t, db.Create(&Album{Artist: "Existing", Name: "Keep Me"}).Error)

	imported, err := SeedDeveloperTop10IfEmpty(t.Context(), db, nil)
	require.NoError(t, err)
	require.False(t, imported)

	var albumCnt int64
	require.NoError(t, db.Model(&Album{}).Count(&albumCnt).Error)
	require.Equal(t, int64(1), albumCnt)
}
