package sip

import (
	"context"
	"sync/atomic"

	"capypbx/internal/store"
)

// featureCodeCache holds the current feature codes (loaded on first use and
// after every change through the API).
type featureCodeCache struct {
	codes atomic.Pointer[[]store.FeatureCode]
}

// featureCodes returns the current feature codes.
func (s *Server) featureCodes() []store.FeatureCode {
	if p := s.fc.codes.Load(); p != nil {
		return *p
	}
	s.ReloadFeatureCodes(context.Background())
	if p := s.fc.codes.Load(); p != nil {
		return *p
	}
	return nil
}

// ReloadFeatureCodes reads the feature codes from the database again.
func (s *Server) ReloadFeatureCodes(ctx context.Context) {
	codes, err := s.st.FeatureCodes(ctx)
	if err != nil {
		s.log.Error("load feature codes", "err", err)
		return
	}
	s.fc.codes.Store(&codes)
}

// featureCode returns the code of a feature ("" if switched off).
func (s *Server) featureCode(feature string) string {
	return store.FeatureCodeMap(s.featureCodes())[feature]
}

// matchFeature finds the feature code of a dialed number.
func (s *Server) matchFeature(dialed string) (feature, arg string, ok bool) {
	return store.MatchFeatureCode(s.featureCodes(), dialed)
}
