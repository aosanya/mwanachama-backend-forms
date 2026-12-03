package mwanachamaforms_test

import (
	"context"
	"errors"
	"testing"

	forms "github.com/aosanya/mwanachama-backend-forms"
	"github.com/aosanya/mwanachama-backend-forms/models"
)

func draftWithQuestion(t *testing.T, m forms.FormManager, title string) (models.Form, models.Question) {
	t.Helper()
	ctx := context.Background()
	f, err := m.Create(ctx, models.Form{Title: title, ClosesAt: "2099-01-01T00:00:00Z", OriginatorChapterID: "g-1", CreatedBy: "author-1", Audience: models.AudienceMember, CollectionMode: models.CollectionSelf})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	q, _, err := m.AddQuestion(ctx, models.QuestionDraft{Question: models.Question{FormID: f.ID, Prompt: "Which street?", AnswerType: models.AnswerFreeText}})
	if err != nil {
		t.Fatalf("AddQuestion: %v", err)
	}
	return f, q
}

func aim(t *testing.T, m forms.FormManager, targets ...models.Target) {
	t.Helper()
	for _, target := range targets {
		if _, err := m.AddTarget(context.Background(), target); err != nil {
			t.Fatalf("AddTarget %+v: %v", target, err)
		}
	}
}

func publishAimed(t *testing.T, m forms.FormManager, formID string) {
	t.Helper()
	if _, _, err := m.Publish(context.Background(), formID, "", "author-1", ""); err != nil {
		t.Fatalf("Publish: %v", err)
	}
}

func TestATargetNamesAGroupOrAPersonNeverBothNeverNeither(t *testing.T) {
	m := newTestManager(t)
	f, _ := draftWithQuestion(t, m, "Form")
	ctx := context.Background()
	for _, bad := range []models.Target{
		{FormID: f.ID},
		{FormID: f.ID, ChapterID: "g-2", PersonID: "person-1"},
	} {
		if _, err := m.AddTarget(ctx, bad); !errors.Is(err, forms.ErrInvalidTarget) {
			t.Fatalf("AddTarget %+v = %v, want ErrInvalidTarget", bad, err)
		}
	}
}

func TestAPersonIsAimedAtOncePerFormAndSeveralPeopleMayBe(t *testing.T) {
	m := newTestManager(t)
	f, _ := draftWithQuestion(t, m, "Form")
	other, _ := draftWithQuestion(t, m, "Other")
	ctx := context.Background()
	aim(t, m, models.Target{FormID: f.ID, PersonID: "person-1"}, models.Target{FormID: f.ID, PersonID: "person-2"}, models.Target{FormID: f.ID, ChapterID: "g-2"}, models.Target{FormID: other.ID, PersonID: "person-1"})
	if _, err := m.AddTarget(ctx, models.Target{FormID: f.ID, PersonID: "person-1"}); !errors.Is(err, forms.ErrDuplicateTarget) {
		t.Fatalf("repeat = %v, want ErrDuplicateTarget", err)
	}
	held, err := m.ListTargets(ctx, f.ID)
	if err != nil || len(held) != 3 {
		t.Fatalf("targets = %+v, %v; want three", held, err)
	}
}

func TestADescendantsFlagDoesNotApplyToAPersonTarget(t *testing.T) {
	m := newTestManager(t)
	f, _ := draftWithQuestion(t, m, "Form")
	got, err := m.AddTarget(context.Background(), models.Target{FormID: f.ID, PersonID: "person-1", IncludesDescendants: true})
	if err != nil {
		t.Fatalf("AddTarget: %v", err)
	}
	if got.IncludesDescendants {
		t.Fatalf("target = %+v, want the flag cleared", got)
	}
}

func TestAPersonTargetReachesThatPersonAndNobodyElse(t *testing.T) {
	m := newTestManager(t)
	ctx := context.Background()
	f, _ := draftWithQuestion(t, m, "For one")
	aim(t, m, models.Target{FormID: f.ID, PersonID: "person-1"})
	publish(t, m, f.ID)

	for person, want := range map[string]int{"person-1": 1, "person-2": 0} {
		got, err := m.ListReachingPerson(ctx, person)
		if err != nil || len(got) != want {
			t.Fatalf("%s reached by %v, %v; want %d", person, titlesOf(got), err, want)
		}
	}
}

func TestAPersonTargetIsWaitingForThePersonEvenInNoGroup(t *testing.T) {
	m := newTestManager(t)
	ctx := context.Background()
	f, _ := draftWithQuestion(t, m, "For one")
	aim(t, m, models.Target{FormID: f.ID, PersonID: "person-1"})
	publish(t, m, f.ID)
	m.UseGroups(groupsByPerson(map[string][]string{}))

	mine, err := m.ListWaiting(ctx, "person-1")
	if err != nil || len(mine) != 1 || mine[0].FormID != f.ID || len(mine[0].ReachedVia) != 0 || mine[0].Answered {
		t.Fatalf("waiting = %+v, %v; want the form, reached through no group, unanswered", mine, err)
	}
	theirs, err := m.ListWaiting(ctx, "person-2")
	if err != nil || len(theirs) != 0 {
		t.Fatalf("waiting for another = %+v, %v; want none", theirs, err)
	}
}

func TestAPersonReachedBothWaysIsReachedOnce(t *testing.T) {
	m := newTestManager(t)
	ctx := context.Background()
	f, _ := draftWithQuestion(t, m, "Both ways")
	aim(t, m, models.Target{FormID: f.ID, ChapterID: "g-class"}, models.Target{FormID: f.ID, PersonID: "person-1"})
	publish(t, m, f.ID)
	m.UseGroups(groupsByPerson(map[string][]string{"person-1": {"g-class"}}))

	reaching, err := m.ListReachingPerson(ctx, "person-1")
	if err != nil || len(reaching) != 1 {
		t.Fatalf("reaching = %v, %v; want once", titlesOf(reaching), err)
	}
	waiting, err := m.ListWaiting(ctx, "person-1")
	if err != nil || len(waiting) != 1 || len(waiting[0].ReachedVia) != 1 || waiting[0].ReachedVia[0] != "g-class" {
		t.Fatalf("waiting = %+v, %v; want once, through g-class", waiting, err)
	}
}

func TestAGroupAimStillReachesOnlyItsGroupWhenAPersonIsAimedToo(t *testing.T) {
	m := newTestManager(t)
	ctx := context.Background()
	f, _ := draftWithQuestion(t, m, "Both ways")
	aim(t, m, models.Target{FormID: f.ID, ChapterID: "g-class"}, models.Target{FormID: f.ID, PersonID: "person-1"})
	publish(t, m, f.ID)
	m.UseGroups(groupsByPerson(map[string][]string{"person-2": {"g-class"}, "person-3": {"g-other"}}))

	for person, want := range map[string]int{"person-2": 1, "person-3": 0} {
		got, err := m.ListReachingPerson(ctx, person)
		if err != nil || len(got) != want {
			t.Fatalf("%s reached by %v, %v; want %d", person, titlesOf(got), err, want)
		}
	}
}

func TestAPersonAimedSendsWithNoGroupStamped(t *testing.T) {
	m := newTestManager(t)
	ctx := context.Background()
	f, q := draftWithQuestion(t, m, "For one")
	aim(t, m, models.Target{FormID: f.ID, PersonID: "person-1"})
	publish(t, m, f.ID)
	m.UseGroups(groupsByPerson(map[string][]string{"person-1": {"g-class"}}))

	answers, err := m.SubmitAnswers(ctx, f.ID, "person-1", []models.Answer{{QuestionID: q.ID, ValueText: "Main street"}})
	if err != nil || len(answers) != 1 || answers[0].ChapterID != "" {
		t.Fatalf("answers = %+v, %v; want one with no group", answers, err)
	}
	waiting, err := m.ListWaiting(ctx, "person-1")
	if err != nil || len(waiting) != 1 || !waiting[0].Answered {
		t.Fatalf("waiting = %+v, %v; want the form answered", waiting, err)
	}
}

func TestAPersonNotAimedCannotReadAFormAimedAtAnotherPerson(t *testing.T) {
	m := newTestManager(t)
	f, _ := draftWithQuestion(t, m, "For one")
	aim(t, m, models.Target{FormID: f.ID, PersonID: "person-1"})
	publish(t, m, f.ID)

	if _, err := m.Get(forms.OnlyReached(context.Background(), "person-1"), f.ID); err != nil {
		t.Fatalf("aimed person Get: %v", err)
	}
	if _, err := m.Get(forms.OnlyReached(context.Background(), "person-2"), f.ID); !errors.Is(err, forms.ErrFormNotFound) {
		t.Fatalf("other person Get = %v, want ErrFormNotFound", err)
	}
}

func TestAPersonTargetLeavesNoGroupPropagation(t *testing.T) {
	m := newTestManager(t)
	f, _ := draftWithQuestion(t, m, "For one")
	aim(t, m, models.Target{FormID: f.ID, PersonID: "person-1"})
	publish(t, m, f.ID)
	rows, err := m.ListPropagation(context.Background(), f.ID)
	if err != nil || len(rows) != 0 {
		t.Fatalf("propagation = %+v, %v; want none", rows, err)
	}
}
