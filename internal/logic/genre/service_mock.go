package genre

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/vincentchyu/sonic-lens/internal/model"
)

// MockGenreService is a mock implementation of GenreService for testing
type MockGenreService struct {
	mock.Mock
}

func (m *MockGenreService) CreateGenre(ctx context.Context, genre *model.Genre) error {
	args := m.Called(ctx, genre)
	return args.Error(0)
}

func (m *MockGenreService) GetGenreByName(ctx context.Context, name string) (*model.Genre, error) {
	args := m.Called(ctx, name)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.(*model.Genre), args.Error(1)
}

func (m *MockGenreService) GetGenreByID(ctx context.Context, id int64) (*model.Genre, error) {
	args := m.Called(ctx, id)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.(*model.Genre), args.Error(1)
}

func (m *MockGenreService) GetAllGenres(ctx context.Context, limit, offset int) ([]*model.Genre, error) {
	args := m.Called(ctx, limit, offset)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.([]*model.Genre), args.Error(1)
}

func (m *MockGenreService) GetAllGenresWithFilter(ctx context.Context, keyword, sortBy string, limit, offset int) ([]*model.Genre, int64, error) {
	args := m.Called(ctx, keyword, sortBy, limit, offset)
	result := args.Get(0)
	if result == nil {
		return nil, args.Get(1).(int64), args.Error(2)
	}
	return result.([]*model.Genre), args.Get(1).(int64), args.Error(2)
}

func (m *MockGenreService) UpdateGenre(ctx context.Context, genre *model.Genre) error {
	args := m.Called(ctx, genre)
	return args.Error(0)
}

func (m *MockGenreService) DeleteGenre(ctx context.Context, id int64) error {
	args := m.Called(ctx, id)
	return args.Error(0)
}

func (m *MockGenreService) IncrementGenrePlayCount(ctx context.Context, name string) error {
	args := m.Called(ctx, name)
	return args.Error(0)
}

func (m *MockGenreService) GetTopGenresWithDetails(ctx context.Context, limit int) ([]*model.TopGenre, error) {
	args := m.Called(ctx, limit)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.([]*model.TopGenre), args.Error(1)
}

func (m *MockGenreService) GetTopGenresWithDetailsByDays(
	ctx context.Context, days int, limit int,
) ([]*model.TopGenre, error) {
	args := m.Called(ctx, days, limit)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.([]*model.TopGenre), args.Error(1)
}

func (m *MockGenreService) GetGenreCount(ctx context.Context) (int64, error) {
	args := m.Called(ctx)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockGenreService) GetTopGenresByPlayCount(ctx context.Context, limit int) ([]*model.Genre, error) {
	args := m.Called(ctx, limit)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.([]*model.Genre), args.Error(1)
}

func (m *MockGenreService) GetAlbumsByGenre(ctx context.Context, genre string, limit, offset int, sortBy string) ([]*model.Album, error) {
	args := m.Called(ctx, genre, limit, offset, sortBy)
	result := args.Get(0)
	if result == nil {
		return nil, args.Error(1)
	}
	return result.([]*model.Album), args.Error(1)
}

func (m *MockGenreService) GetAlbumsByGenreCount(ctx context.Context, genre string) (int64, error) {
	args := m.Called(ctx, genre)
	return args.Get(0).(int64), args.Error(1)
}

func (m *MockGenreService) ResolveGenreTest(ctx context.Context, rawTag string) (segment string, canonicalEng string, canonicalZh string, isMatched bool, normalized string) {
	args := m.Called(ctx, rawTag)
	return args.String(0), args.String(1), args.String(2), args.Bool(3), args.String(4)
}
