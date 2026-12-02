package models

import "testing"

func versionedSources() []LandingSource {
	return []LandingSource{
		{Question: Question{ID: "q-ward", Prompt: "Ward", AnswerType: AnswerFreeText, Version: 3}, Answer: Answer{ValueText: "Kertváros"}},
		{Question: Question{ID: "q-street", Prompt: "Which street", AnswerType: AnswerFreeText, Version: 1}, Answer: Answer{ValueText: "Malom utca"}},
	}
}

func versionedLandsIn() LandsIn {
	return LandsIn{
		Record:   "response",
		KeyedBy:  []string{"consultation_reference"},
		FieldMap: map[string]string{"Ward": "ward", "Which street": "street"},
	}
}

func TestLandCarriesTheFormIDAndOneEntryPerQuestionOrderedByField(t *testing.T) {
	landed, err := versionedLandsIn().Land(versionedSources(), map[string]string{"consultation_reference": "C-1", "form": "form-9"})
	if err != nil {
		t.Fatal(err)
	}
	if landed.FormID != "form-9" {
		t.Fatalf("form_id = %q", landed.FormID)
	}
	want := []LandedQuestion{
		{Field: "street", QuestionID: "q-street", Version: 1},
		{Field: "ward", QuestionID: "q-ward", Version: 3},
	}
	if len(landed.Questions) != len(want) {
		t.Fatalf("questions = %+v", landed.Questions)
	}
	for i := range want {
		if landed.Questions[i] != want[i] {
			t.Fatalf("questions[%d] = %+v, want %+v", i, landed.Questions[i], want[i])
		}
	}
}

func TestLandKeepsOneEntryPerFieldWhenTwoQuestionsShareIt(t *testing.T) {
	landsIn := LandsIn{Record: "response", KeyedBy: []string{"consultation_reference"}, FieldMap: map[string]string{"Ward": "ward", "Old ward": "ward"}}
	sources := []LandingSource{
		{Question: Question{ID: "q-old", Prompt: "Old ward", AnswerType: AnswerFreeText, Version: 1}, Answer: Answer{ValueText: "A"}},
		{Question: Question{ID: "q-new", Prompt: "Ward", AnswerType: AnswerFreeText, Version: 2}, Answer: Answer{ValueText: "B"}},
	}
	landed, err := landsIn.Land(sources, map[string]string{"consultation_reference": "C-1", "form": "form-9"})
	if err != nil {
		t.Fatal(err)
	}
	if len(landed.Questions) != 1 || landed.Questions[0].QuestionID != "q-new" || landed.Fields["ward"] != "B" {
		t.Fatalf("questions = %+v fields = %v", landed.Questions, landed.Fields)
	}
}

func TestLandLeavesTheFormIDEmptyWhenTheContextNamesNone(t *testing.T) {
	landed, err := versionedLandsIn().Land(versionedSources(), map[string]string{"consultation_reference": "C-1"})
	if err != nil {
		t.Fatal(err)
	}
	if landed.FormID != "" {
		t.Fatalf("form_id = %q", landed.FormID)
	}
}
