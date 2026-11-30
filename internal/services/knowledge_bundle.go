package services

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Andr0id88/hivemind/internal/knowledge"
	"github.com/Andr0id88/hivemind/internal/knowledgebundle"
	"golang.org/x/sys/unix"
)

type bundleSnapshot struct {
	created time.Time
	raw     []byte
	restore *knowledge.BundleRestore
}
type BundleExportView struct {
	Token    string                   `json:"token"`
	Manifest knowledgebundle.Manifest `json:"manifest"`
	Filename string                   `json:"filename"`
}
type BundleRestoreView struct {
	knowledge.RestoreView
	Token string `json:"token"`
}

func (s *KnowledgeService) retainBundle(snapshot bundleSnapshot) (string, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(nonce[:])
	s.bundleMu.Lock()
	defer s.bundleMu.Unlock()
	if s.bundles == nil {
		s.bundles = map[string]bundleSnapshot{}
	}
	for k, v := range s.bundles {
		if time.Since(v.created) > 15*time.Minute {
			delete(s.bundles, k)
		}
	}
	if len(s.bundles) >= 4 {
		var oldest string
		var at time.Time
		for k, v := range s.bundles {
			if oldest == "" || v.created.Before(at) {
				oldest = k
				at = v.created
			}
		}
		delete(s.bundles, oldest)
	}
	snapshot.created = time.Now()
	s.bundles[token] = snapshot
	return token, nil
}
func (s *KnowledgeService) takeBundle(token string, restore bool) (bundleSnapshot, error) {
	s.bundleMu.Lock()
	defer s.bundleMu.Unlock()
	snapshot, ok := s.bundles[token]
	if !ok || time.Since(snapshot.created) > 15*time.Minute || (snapshot.restore != nil) != restore {
		return bundleSnapshot{}, errors.New("backup preview expired; preview again")
	}
	delete(s.bundles, token)
	return snapshot, nil
}
func (s *KnowledgeService) PreviewBundleExport(scope string, selection knowledge.BundleSelection) (BundleExportView, error) {
	b, err := s.library.ExportBundle(scope, selection)
	if err != nil {
		return BundleExportView{}, err
	}
	raw, err := knowledgebundle.Encode(b)
	if err != nil {
		return BundleExportView{}, err
	}
	token, err := s.retainBundle(bundleSnapshot{raw: raw})
	return BundleExportView{Token: token, Manifest: b.Manifest, Filename: "hivemind-" + b.Manifest.Scope + "-knowledge.zip"}, err
}
func (s *KnowledgeService) SaveBundleExport(token, path string) (string, error) {
	if !filepath.IsAbs(path) || strings.ToLower(filepath.Ext(path)) != ".zip" {
		return "", errors.New("choose an absolute local path ending in .zip")
	}
	snapshot, err := s.takeBundle(token, false)
	if err != nil {
		return "", err
	}
	b, err := knowledgebundle.Decode(snapshot.raw)
	if err != nil {
		return "", err
	}
	if len(b.Files) == 0 {
		return "", errors.New("no included files; change the selection and preview again")
	}
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", fmt.Errorf("save backup (preview again to retry): %w", err)
	}
	_, err = f.Write(snapshot.raw)
	if err == nil {
		err = f.Sync()
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	parent, err := os.Open(filepath.Dir(path))
	if err != nil {
		return "", fmt.Errorf("backup written, but its directory could not be synced: %w", err)
	}
	err = parent.Sync()
	closeErr := parent.Close()
	if err = errors.Join(err, closeErr); err != nil {
		return "", fmt.Errorf("backup written, but its directory could not be synced: %w", err)
	}
	return filepath.Clean(path), nil
}
func (s *KnowledgeService) PreviewBundleRestore(path string, m knowledge.BundleMapping) (BundleRestoreView, error) {
	if !filepath.IsAbs(path) {
		return BundleRestoreView{}, errors.New("choose an absolute local backup path")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return BundleRestoreView{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return BundleRestoreView{}, err
	}
	if !st.Mode().IsRegular() || st.Size() > knowledgebundle.MaxArchive {
		return BundleRestoreView{}, errors.New("backup must be a regular ZIP file within the 40 MiB limit")
	}
	raw, err := io.ReadAll(io.LimitReader(f, knowledgebundle.MaxArchive+1))
	if err != nil {
		return BundleRestoreView{}, err
	}
	p, err := s.library.PreviewBundleRestore(raw, m)
	if err != nil {
		return BundleRestoreView{}, err
	}
	recovery, err := s.recovery().List()
	if err != nil {
		return BundleRestoreView{}, fmt.Errorf("cannot inspect recovery drafts: %w", err)
	}
	for _, w := range recovery.Warnings {
		p.View.Warnings = append(p.View.Warnings, "Recovery journal: "+w)
	}
	destinations := map[string]bool{}
	for _, c := range p.View.Changes {
		destinations[c.Destination] = true
	}
	n := 0
	for _, draft := range recovery.Drafts {
		if destinations[draft.Doc.Path] {
			n++
		}
	}
	if n > 0 {
		p.View.Warnings = append(p.View.Warnings, fmt.Sprintf("%d restored files have recovery drafts. These copies will remain; saving them later may report a disk conflict.", n))
	}
	token, err := s.retainBundle(bundleSnapshot{restore: p})
	return BundleRestoreView{RestoreView: p.View, Token: token}, err
}
func (s *KnowledgeService) ApplyBundleRestore(token string) (knowledge.RestoreResult, error) {
	snapshot, err := s.takeBundle(token, true)
	if err != nil {
		return knowledge.RestoreResult{}, err
	}
	result, err := snapshot.restore.Apply()
	// A partial result must reach the UI with the recovery location, rather than
	// being discarded by RPC error handling. Preflight errors have no journal.
	if err != nil && result.Journal == "" {
		return result, err
	}
	return result, nil
}
