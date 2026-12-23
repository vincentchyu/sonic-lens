package model

import (
	"context"
	"regexp"
	"testing"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestDeleteAlbumReleaseMBByAlbumIDTx(t *testing.T) {
	_, mock := newModelTestDB(t)

	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `album_release_mb` WHERE album_id = ?")).
		WithArgs(int64(21)).
		WillReturnResult(sqlmock.NewResult(0, 2))

	require.NoError(t, DeleteAlbumReleaseMBByAlbumIDTx(GetDB(), 21))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestDeleteAlbumReleaseMBByAlbumIDUsesContextDB(t *testing.T) {
	_, mock := newModelTestDB(t)
	ctx := context.Background()

	mock.ExpectExec(regexp.QuoteMeta("DELETE FROM `album_release_mb` WHERE album_id = ?")).
		WithArgs(int64(22)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	require.NoError(t, DeleteAlbumReleaseMBByAlbumID(ctx, 22))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestLinkAlbumToMBIDTx(t *testing.T) {
	_, mock := newModelTestDB(t)

	rows := sqlmock.NewRows([]string{"id", "album_id", "release_mb_id", "mbid", "confirmed", "created_at"})

	mock.ExpectExec(regexp.QuoteMeta(
		"UPDATE `album_release_mb` SET `confirmed`=? WHERE album_id = ? AND release_mb_id <> ? AND confirmed = ?",
	)).
		WithArgs(false, int64(30), int64(40), true).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT * FROM `album_release_mb` WHERE album_id = ? AND release_mb_id = ? ORDER BY `album_release_mb`.`id` LIMIT ?",
	)).
		WithArgs(int64(30), int64(40), 1).
		WillReturnRows(rows)
	mock.ExpectExec(regexp.QuoteMeta(
		"INSERT INTO `album_release_mb` (`album_id`,`release_mb_id`,`mbid`,`confirmed`) VALUES (?,?,?,?)",
	)).
		WithArgs(int64(30), int64(40), "mbid-30", true).
		WillReturnResult(sqlmock.NewResult(5, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `album` SET `sync_status`=?,`updated_at`=? WHERE id = ?")).
		WithArgs(2, modelTestNow, int64(30)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(
		regexp.QuoteMeta("INSERT INTO `library_change_log` (`entity_type`,`entity_id`,`operation`) VALUES (?,?,?)"),
	).
		WithArgs("album", int64(30), "upsert").
		WillReturnResult(sqlmock.NewResult(1, 1))

	require.NoError(t, LinkAlbumToMBIDTx(GetDB(), 30, 40, "mbid-30"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestLinkAlbumToMBIDUsesContextDB(t *testing.T) {
	_, mock := newModelTestDB(t)
	ctx := context.Background()

	rows := sqlmock.NewRows([]string{"id", "album_id", "release_mb_id", "mbid", "confirmed", "created_at"})

	mock.ExpectBegin()
	mock.ExpectExec(regexp.QuoteMeta(
		"UPDATE `album_release_mb` SET `confirmed`=? WHERE album_id = ? AND release_mb_id <> ? AND confirmed = ?",
	)).
		WithArgs(false, int64(31), int64(41), true).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT * FROM `album_release_mb` WHERE album_id = ? AND release_mb_id = ? ORDER BY `album_release_mb`.`id` LIMIT ?",
	)).
		WithArgs(int64(31), int64(41), 1).
		WillReturnRows(rows)
	mock.ExpectExec(regexp.QuoteMeta(
		"INSERT INTO `album_release_mb` (`album_id`,`release_mb_id`,`mbid`,`confirmed`) VALUES (?,?,?,?)",
	)).
		WithArgs(int64(31), int64(41), "mbid-31", true).
		WillReturnResult(sqlmock.NewResult(7, 1))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `album` SET `sync_status`=?,`updated_at`=? WHERE id = ?")).
		WithArgs(2, modelTestNow, int64(31)).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(
		regexp.QuoteMeta("INSERT INTO `library_change_log` (`entity_type`,`entity_id`,`operation`) VALUES (?,?,?)"),
	).
		WithArgs("album", int64(31), "upsert").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	require.NoError(t, LinkAlbumToMBID(ctx, 31, 41, "mbid-31"))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestLinkAlbumToMBIDTxRejectsInvalidIDs(t *testing.T) {
	db, mock := newModelTestDB(t)

	err := LinkAlbumToMBIDTx(db, 30, 0, "mbid-30")
	require.ErrorContains(t, err, "release_mb_id")

	err = LinkAlbumToMBIDTx(db, 0, 40, "mbid-30")
	require.ErrorContains(t, err, "album_id")

	err = LinkAlbumToMBIDTx(db, 30, 40, "   ")
	require.ErrorContains(t, err, "mbid")

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestSaveReleaseMBTxBackfillsExistingID(t *testing.T) {
	db, mock := newModelTestDB(t)

	rows := sqlmock.NewRows([]string{"id", "mbid", "album_id", "name", "json_data"}).
		AddRow(int64(88), "mbid-88", int64(4798), "Old Name", "{}")

	mock.ExpectQuery(regexp.QuoteMeta(
		"SELECT * FROM `release_mb` WHERE mbid = ? AND album_id = ? ORDER BY `release_mb`.`id` LIMIT ?",
	)).
		WithArgs("mbid-88", int64(4798), 1).
		WillReturnRows(rows)
	mock.ExpectExec(regexp.QuoteMeta(
		"UPDATE `release_mb` SET `json_data`=?,`name`=?,`updated_at`=? WHERE `id` = ?",
	)).
		WithArgs(`{"title":"Cut Off!"}`, "Cut Off!", modelTestNow, int64(88)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	item := &ReleaseMB{
		MBID:     "mbid-88",
		AlbumID:  4798,
		Name:     "Cut Off!",
		JSONData: `{"title":"Cut Off!"}`,
	}
	require.NoError(t, SaveReleaseMBTx(db, item))
	require.Equal(t, int64(88), item.ID)
	require.NoError(t, mock.ExpectationsWereMet())
}
