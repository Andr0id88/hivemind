package publication

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type remoteFixture struct {
	observation    Observation
	calls          []Plan
	failure        error
	observeFailure error
	during         func(Plan)
}

func (r *remoteFixture) Observe(Record, Action, string) (Observation, error) {
	return r.observation, r.observeFailure
}
func (r *remoteFixture) Execute(p Plan) (Receipt, error) {
	r.calls = append(r.calls, p)
	if r.during != nil {
		r.during(p)
	}
	return Receipt{URL: "https://github.com/fixture/repo/pull/7", SHA: p.Record.Head}, r.failure
}
func fixtureEngine(t *testing.T) (*Engine, *Record, *remoteFixture) {
	t.Helper()
	record := &Record{TaskID: "task-1", Repo: t.TempDir(), Repository: "fixture/repo", Issue: 7, State: "open", Branch: "hive/change", Base: "main", Head: strings.Repeat("a", 40), CheckID: "check-1", CheckFingerprint: "fingerprint", CheckCommand: "make test", CheckReady: true}
	remote := &remoteFixture{observation: Observation{Repository: "fixture/repo", PushURL: "git@github.com:fixture/repo.git", BaseSHA: strings.Repeat("b", 40), IssueState: "open", IssueUpdated: "revision-1"}}
	e := &Engine{Dir: filepath.Join(t.TempDir(), "publications"), Local: func(string) (Record, error) { return *record, nil }, Remote: remote}
	return e, record, remote
}
func TestPublicationExactReviewAndNoMutationWhileBrowsing(t *testing.T) {
	e, record, remote := fixtureEngine(t)
	if list, err := e.List(record.TaskID); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
	preview, err := e.Preview(record.TaskID, Push, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(remote.calls) != 0 {
		t.Fatal("preview published")
	}
	record.Head = strings.Repeat("c", 40)
	if _, err = e.Apply(preview.Plan.ID); err == nil {
		t.Fatal("stale commit published")
	}
	if len(remote.calls) != 0 {
		t.Fatal("stale apply mutated remote")
	}
	record.Head = preview.Plan.Record.Head
	remote.observation.HeadSHA = strings.Repeat("d", 40)
	if _, err = e.Apply(preview.Plan.ID); err == nil {
		t.Fatal("changed remote published")
	}
	remote.observation.HeadSHA = ""
	remote.during = func(p Plan) {
		saved, err := e.read(p.ID)
		if err != nil || saved.State != "pending" {
			t.Fatal("intent not durable before remote action", saved, err)
		}
	}
	result, err := e.Apply(preview.Plan.ID)
	if err != nil || result.State != "confirmed" || len(remote.calls) != 1 {
		t.Fatal(result, err)
	}
	if _, err = e.Apply(preview.Plan.ID); err == nil || len(remote.calls) != 1 {
		t.Fatal("replayed a publication")
	}
	path, _ := e.path(preview.Plan.ID)
	for _, p := range []string{e.Dir, path} {
		st, err := os.Stat(p)
		if err != nil || st.Mode().Perm()&0077 != 0 {
			t.Fatal("public operation record", p, err)
		}
	}
}
func TestPublicationUnknownOutcomesReconcileWithoutRepeating(t *testing.T) {
	e, r, remote := fixtureEngine(t)
	remote.failure = errors.New("fixture network timeout")
	preview, err := e.Preview(r.TaskID, Comment, "", "Reviewed local progress. Not yet integrated remotely.")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.Plan.Body, Marker(preview.Plan.ID)) {
		t.Fatal("exact reviewed tracking marker absent")
	}
	result, err := e.Apply(preview.Plan.ID)
	if err != nil || result.State != "unknown" {
		t.Fatal(result, err)
	}
	reopened := &Engine{Dir: e.Dir, Local: e.Local, Remote: remote}
	list, err := reopened.List(r.TaskID)
	if err != nil || len(list) != 1 || list[0].State != "unknown" {
		t.Fatal("unknown outcome not durable", list, err)
	}
	if _, err = reopened.Preview(r.TaskID, Comment, "", "Try again"); err == nil {
		t.Fatal("unknown action duplicated through new preview")
	}
	result, err = reopened.Reconcile(preview.Plan.ID)
	if err != nil || result.State != "unknown" || len(remote.calls) != 1 {
		t.Fatal("absence caused an unsafe retry", result, err)
	}
	remote.observation.CommentBodyHash = bodyHash(preview.Plan.Body)
	remote.observation.CommentURL = "https://github.com/fixture/repo/issues/7#issuecomment-123"
	result, err = reopened.Reconcile(preview.Plan.ID)
	if err != nil || result.State != "confirmed" || result.Receipt.URL != remote.observation.CommentURL || len(remote.calls) != 1 {
		t.Fatal(result, err)
	}
}
func TestPublicationPendingAfterCrashIsUnknownAndKeepsIdentity(t *testing.T) {
	e, r, remote := fixtureEngine(t)
	preview, err := e.Preview(r.TaskID, Push, "", "")
	if err != nil {
		t.Fatal(err)
	}
	preview.State = "pending"
	if err = e.save(preview); err != nil {
		t.Fatal(err)
	}
	list, err := e.List(r.TaskID)
	if err != nil || list[0].State != "unknown" {
		t.Fatal(list, err)
	}
	remote.observation.HeadSHA = r.Head
	result, err := e.Reconcile(preview.Plan.ID)
	if err != nil || result.State != "confirmed" || len(remote.calls) != 0 {
		t.Fatal("recovery repeated remote mutation", result, err)
	}
}
func TestCloseRequiresRecordedAndRemoteIntegrationNotLocalDone(t *testing.T) {
	e, r, remote := fixtureEngine(t)
	r.State = "merged"
	if _, err := e.Preview(r.TaskID, CloseIssue, "", ""); err == nil {
		t.Fatal("legacy task inferred integration")
	}
	r.FinalTaskSHA = strings.Repeat("c", 40)
	r.IntegrationSHA = strings.Repeat("d", 40)
	if _, err := e.Preview(r.TaskID, CloseIssue, "", ""); err == nil {
		t.Fatal("local merged state closed remote issue")
	}
	remote.observation.Integrated = true
	preview, err := e.Preview(r.TaskID, CloseIssue, "", "")
	if err != nil {
		t.Fatal(err)
	}
	remote.observation.BaseSHA = strings.Repeat("e", 40)
	if _, err = e.Apply(preview.Plan.ID); err == nil {
		t.Fatal("unreviewed remote revision accepted")
	}
	if len(remote.calls) != 0 {
		t.Fatal("close performed without exact review")
	}
}
func TestPushDoesNotPublishBaseOrUnverifiedWork(t *testing.T) {
	for _, change := range []func(*Record){func(r *Record) { r.State = "merged" }, func(r *Record) { r.Dirty = true }, func(r *Record) { r.Busy = true }, func(r *Record) { r.CheckReady = false }} {
		e, r, _ := fixtureEngine(t)
		change(r)
		if _, err := e.Preview(r.TaskID, Push, "", ""); err == nil {
			t.Fatal("unready/integrated task accepted")
		}
	}
	e, r, remote := fixtureEngine(t)
	if _, err := e.Preview(r.TaskID, DraftPR, "Reviewed title", "Reviewed body"); err == nil {
		t.Fatal("draft implicitly pushed branch")
	}
	remote.observation.HeadSHA = r.Head
	remote.observation.PRHeadSHA = r.Head
	remote.observation.PRURL = "https://github.com/fixture/repo/pull/7"
	preview, err := e.Preview(r.TaskID, DraftPR, "Reviewed title", "Reviewed body")
	if err != nil {
		t.Fatal(err)
	}
	result, err := e.Apply(preview.Plan.ID)
	if err != nil || result.State != "confirmed" || len(remote.calls) != 0 {
		t.Fatal("duplicated existing PR", result, err)
	}
}
func TestPublicationExpiryAndCorruptJournalAreVisible(t *testing.T) {
	e, r, remote := fixtureEngine(t)
	now := time.Now()
	e.Now = func() time.Time { return now }
	preview, err := e.Preview(r.TaskID, Push, "", "")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(16 * time.Minute)
	if _, err = e.Apply(preview.Plan.ID); err == nil || len(remote.calls) != 0 {
		t.Fatal("expired preview published")
	}
	path, _ := e.path(preview.Plan.ID)
	os.WriteFile(path, []byte("broken"), 0600)
	if _, err = e.List(r.TaskID); err == nil {
		t.Fatal("corrupt journal shown as empty history")
	}
}

func TestPublicationReconciliationNeedsExactReviewedContent(t *testing.T) {
	for _, action := range []Action{DraftPR, Comment} {
		t.Run(string(action), func(t *testing.T) {
			e, r, remote := fixtureEngine(t)
			remote.observation.HeadSHA = r.Head
			op, err := e.Preview(r.TaskID, action, "Reviewed title", "Reviewed body")
			if err != nil {
				t.Fatal(err)
			}
			op.State = "unknown"
			if err = e.save(op); err != nil {
				t.Fatal(err)
			}
			remote.observation.PRURL = "https://github.com/fixture/repo/pull/1"
			remote.observation.PRHeadSHA = strings.Repeat("b", 40)
			remote.observation.CommentURL = "https://github.com/fixture/repo/issues/7#issuecomment-1"
			remote.observation.CommentBodyHash = bodyHash("Edited body\n" + Marker(op.Plan.ID))
			got, err := e.Reconcile(op.Plan.ID)
			if err != nil || got.State != "unknown" {
				t.Fatal("unreviewed remote content confirmed", got, err)
			}
			remote.observation.PRHeadSHA = r.Head
			remote.observation.CommentBodyHash = bodyHash(op.Plan.Body)
			got, err = e.Reconcile(op.Plan.ID)
			if err != nil || got.State != "confirmed" || len(remote.calls) != 0 {
				t.Fatal(got, err)
			}
		})
	}
}
func TestPublicationSHAWidths(t *testing.T) {
	for _, n := range []int{39, 40, 41, 63, 64, 65} {
		if shaPattern.MatchString(strings.Repeat("a", n)) != (n == 40 || n == 64) {
			t.Fatal(n)
		}
	}
}
func TestPublicationRejectsEmptyCommentBeforeTrackingMarker(t *testing.T) {
	e, r, remote := fixtureEngine(t)
	for _, body := range []string{"", " \n\t"} {
		if _, err := e.Preview(r.TaskID, Comment, "", body); err == nil {
			t.Fatal("marker-only comment accepted")
		}
	}
	rows, err := e.List(r.TaskID)
	if err != nil || len(rows) != 0 || len(remote.calls) != 0 {
		t.Fatal(rows, err)
	}
}

func TestPRTextUpdateBindsOriginalTextAndReconcilesExactTarget(t *testing.T) {
	e, r, remote := fixtureEngine(t)
	o := &remote.observation
	o.HeadSHA, o.PRHeadSHA = r.Head, r.Head
	o.PRURL, o.PRNumber = "https://github.com/fixture/repo/pull/8", 8
	o.PRTitle, o.PRBody, o.PRUpdated = "Original", "Original body", "revision-1"
	preview, err := e.Preview(r.TaskID, UpdatePR, "Reviewed title", "Reviewed body")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Plan.Remote.PRBody != "Original body" || len(remote.calls) != 0 {
		t.Fatal("missing immutable original text")
	}
	o.PRBody = "Someone else's edit"
	if _, err = e.Apply(preview.Plan.ID); err == nil || len(remote.calls) != 0 {
		t.Fatal("overwrote changed description", err)
	}
	o.PRBody = "Original body"
	remote.failure = errors.New("lost response")
	result, err := e.Apply(preview.Plan.ID)
	if err != nil || result.State != "unknown" {
		t.Fatal(result, err)
	}
	o.PRTitle, o.PRBody = preview.Plan.Title, preview.Plan.Body
	o.PRNumber, o.PRURL = 9, "https://github.com/fixture/repo/pull/9"
	result, err = e.Reconcile(preview.Plan.ID)
	if err != nil || result.State != "unknown" {
		t.Fatal("different PR accepted", result, err)
	}
	o.PRNumber, o.PRURL = 8, preview.Plan.Remote.PRURL
	reopened := &Engine{Dir: e.Dir, Local: e.Local, Remote: remote}
	result, err = reopened.Reconcile(preview.Plan.ID)
	if err != nil || result.State != "confirmed" || len(remote.calls) != 1 {
		t.Fatal(result, err)
	}
}

func TestPRTextUpdateRequiresExistingPublishedCheckedTask(t *testing.T) {
	for _, change := range []func(*Record, *Observation){
		func(r *Record, o *Observation) { o.PRURL = "" },
		func(r *Record, o *Observation) { o.PRNumber = 0 },
		func(r *Record, o *Observation) { o.PRUpdated = "" },
		func(r *Record, o *Observation) { o.PRHeadSHA = strings.Repeat("b", 40) },
		func(r *Record, o *Observation) { r.CheckReady = false },
		func(r *Record, o *Observation) { r.Busy = true },
	} {
		e, r, remote := fixtureEngine(t)
		o := &remote.observation
		o.HeadSHA, o.PRHeadSHA = r.Head, r.Head
		o.PRURL, o.PRNumber, o.PRUpdated = "https://github.com/fixture/repo/pull/8", 8, "revision-1"
		change(r, o)
		if _, err := e.Preview(r.TaskID, UpdatePR, "Title", "Body"); err == nil {
			t.Fatal("unsafe update accepted", r, o)
		}
	}
}
