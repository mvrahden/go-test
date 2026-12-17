package user

import (
	"testing"

	"github.com/stretchr/testify/suite"
)

type UserSuite struct {
	suite.Suite
	store *Store
}

func (s *UserSuite) SetupTest() {
	s.store = NewStore()
	s.store.Add("1", "Ada")
}

func (s *UserSuite) TestFind() {
	name, err := s.store.Find("1")
	s.Require().NoError(err)
	s.Equal("Ada", name)

	_, err = s.store.Find("2")
	s.ErrorIs(err, ErrNotFound)
}

func TestUserSuite(t *testing.T) { suite.Run(t, new(UserSuite)) }
