package mwanachamaforms_test

import (
	"context"
	"testing"

	"github.com/aosanya/mwanachama-backend-forms/models"
)

func openRoundWriting(t *testing.T) (roundOf, *collectingWriter) {
	t.Helper()
	w := &collectingWriter{}
	m := gatedManager(t, nil)
	m.UseRecordWriters(writersFor("catalog", w))
	r := openableRound(t, m, personLandsIn())
	if _, _, err := m.Publish(context.Background(), r.form.ID, "", "author-1", ""); err != nil {
		t.Fatalf("Publish: %v", err)
	}
	return r, w
}

func landedQuestionFor(record models.LandedRecord, field string) (models.LandedQuestion, bool) {
	for _, q := range record.Questions {
		if q.Field == field {
			return q, true
		}
	}
	return models.LandedQuestion{}, false
}

func TestALandedRecordNamesTheFormAndEachQuestionVersionAnswered(t *testing.T) {
	r, w := openRoundWriting(t)
	if err := r.send(t, "mem-1", "Ilona Test", "North"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if len(w.written) != 1 {
		t.Fatalf("records written = %d, want 1", len(w.written))
	}
	landed := w.written[0]
	if landed.FormID != r.form.ID {
		t.Fatalf("form_id = %q, want %q", landed.FormID, r.form.ID)
	}
	if len(landed.Questions) != 2 {
		t.Fatalf("questions = %+v, want one per answer", landed.Questions)
	}
	ward, found := landedQuestionFor(landed, "ward")
	if !found || ward.QuestionID != r.ward.ID || ward.Version != 1 {
		t.Fatalf("ward entry = %+v, want question %s at version 1", ward, r.ward.ID)
	}
	name, found := landedQuestionFor(landed, "full_name")
	if !found || name.QuestionID != r.name.ID || name.Version != 1 {
		t.Fatalf("full_name entry = %+v, want question %s at version 1", name, r.name.ID)
	}
}

func TestALandedRecordCarriesTheVersionOfTheQuestionTheAnswerNames(t *testing.T) {
	r, w := openRoundWriting(t)
	ctx := context.Background()
	next, err := r.m.VersionQuestion(ctx, r.ward.ID, "author-1", models.QuestionDraft{Question: models.Question{Prompt: "Ward"}})
	if err != nil {
		t.Fatalf("VersionQuestion: %v", err)
	}
	send := func(wardQuestionID string) {
		t.Helper()
		_, err := r.m.SubmitAnswers(ctx, r.form.ID, "mem-1", []models.Answer{
			{QuestionID: r.name.ID, ValueText: "Ilona Test"},
			{QuestionID: wardQuestionID, ValueText: "North"},
		})
		if err != nil {
			t.Fatalf("send: %v", err)
		}
	}
	send(r.ward.ID)
	send(next.Question.ID)

	earlier, _ := landedQuestionFor(w.written[0], "ward")
	later, _ := landedQuestionFor(w.written[1], "ward")
	if earlier.QuestionID != r.ward.ID || earlier.Version != 1 {
		t.Fatalf("answer to the superseded question = %+v, want %s at version 1", earlier, r.ward.ID)
	}
	if later.QuestionID != next.Question.ID || later.Version != 2 {
		t.Fatalf("answer to the new question = %+v, want %s at version 2", later, next.Question.ID)
	}
}
