package api

import "testing"

func TestPlazaListRefreshOnlyAfterAwaitedReview(t *testing.T) {
	s := &Server{}
	s.plazaAwaitReview.Store(int64(7), struct{}{})
	if _, ok := s.plazaAwaitReview.Load(int64(7)); !ok {
		t.Fatal("new share should wait for review before plaza refresh")
	}
	s.finishPlazaShareReview(nil)
	if _, ok := s.plazaAwaitReview.Load(int64(7)); !ok {
		t.Fatal("nil row must not drop await marker")
	}
}
