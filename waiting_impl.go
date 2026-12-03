package mwanachamaforms

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/aosanya/mwanachama-backend-forms/models"
)

type Groups func(ctx context.Context, callerID string) ([]string, error)

func (m *formManager) UseGroups(g Groups) { m.groups = g }

func (m *formManager) ListWaiting(ctx context.Context, callerID string) ([]models.WaitingForm, error) {
	if callerID == "" {
		return []models.WaitingForm{}, nil
	}
	var groups []string
	if m.groups != nil {
		held, err := m.groups(ctx, callerID)
		if err != nil {
			return nil, fmt.Errorf("ListWaiting: %w", err)
		}
		groups = held
	}

	reached := map[string][]string{}
	if len(groups) > 0 {
		through, err := m.reachedThrough(ctx, groups)
		if err != nil {
			return nil, fmt.Errorf("ListWaiting: %w", err)
		}
		reached = through
	}
	aimed, err := m.formsAimedAtPerson(ctx, callerID)
	if err != nil {
		return nil, fmt.Errorf("ListWaiting: %w", err)
	}
	for _, id := range aimed {
		if _, through := reached[id]; !through {
			reached[id] = []string{}
		}
	}
	if len(reached) == 0 {
		return []models.WaitingForm{}, nil
	}

	ids := make([]string, 0, len(reached))
	for id := range reached {
		ids = append(ids, id)
	}
	forms, err := listOf[models.Form](m,
		m.q(ctx, roleForm).Where("id IN ? AND status = ?", ids, string(models.StatusOpen)), roleForm)
	if err != nil {
		return nil, fmt.Errorf("ListWaiting: %w", err)
	}

	now := time.Now()
	out := make([]models.WaitingForm, 0, len(forms))
	for _, f := range forms {
		if f.Standing || f.OutsideWindow(now) {
			continue
		}
		row, err := m.waitingRow(ctx, f, callerID, groups, reached[f.ID])
		if err != nil {
			return nil, fmt.Errorf("ListWaiting: %w", err)
		}
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ClosesAt != out[j].ClosesAt {
			return out[i].ClosesAt < out[j].ClosesAt
		}
		return out[i].FormID < out[j].FormID
	})
	return out, nil
}

func (m *formManager) reachedThrough(ctx context.Context, groups []string) (map[string][]string, error) {
	type reach struct {
		FormID    string
		ChapterID string
	}
	var rows []reach
	for _, role := range []string{rolePropagation, roleTarget} {
		var found []reach
		if err := m.q(ctx, role).Select("form_id, chapter_id").
			Where("chapter_id IN ?", groups).Find(&found).Error; err != nil {
			return nil, err
		}
		rows = append(rows, found...)
	}

	via := map[string]map[string]bool{}
	for _, r := range rows {
		if via[r.FormID] == nil {
			via[r.FormID] = map[string]bool{}
		}
		via[r.FormID][r.ChapterID] = true
	}
	out := make(map[string][]string, len(via))
	for formID, chapters := range via {
		list := make([]string, 0, len(chapters))
		for c := range chapters {
			list = append(list, c)
		}
		sort.Strings(list)
		out[formID] = list
	}
	return out, nil
}

func (m *formManager) waitingRow(ctx context.Context, f models.Form, callerID string, groups, via []string) (models.WaitingForm, error) {
	questions, err := m.currentQuestionCount(ctx, f.ID)
	if err != nil {
		return models.WaitingForm{}, err
	}
	period, err := currentPeriodKey(f, time.Now())
	if err != nil {
		return models.WaitingForm{}, err
	}
	answeredAs := []string{}
	if err := m.q(ctx, roleSubmission).Where("form_id = ? AND member_id = ? AND period_key = ? AND withdrawn_at = ''", f.ID, callerID, period).
		Order("chapter_id").Pluck("chapter_id", &answeredAs).Error; err != nil {
		return models.WaitingForm{}, err
	}
	unanswered, err := m.groupsLeftToAnswerAs(ctx, f.ID, groups, answeredAs)
	if err != nil {
		return models.WaitingForm{}, err
	}
	return models.WaitingForm{
		FormID:              f.ID,
		Title:               f.Title,
		OriginatorChapterID: f.OriginatorChapterID,
		PublisherName:       f.PublisherName,
		PublishingAuthority: f.PublishingAuthority,
		PublishedAt:         f.PublishedAt,
		OpensAt:             f.OpensAt,
		ClosesAt:            f.ClosesAt,
		Questions:           questions,
		ReachedVia:          via,
		Answered:            len(answeredAs) > 0 && len(unanswered) == 0,
		AnsweredAs:          answeredAs,
		UnansweredAs:        unanswered,
	}, nil
}

func (m *formManager) groupsLeftToAnswerAs(ctx context.Context, formID string, groups, answeredAs []string) ([]string, error) {
	if len(groups) == 0 {
		return []string{}, nil
	}
	var targets []string
	if err := m.q(ctx, roleTarget).Where("form_id = ? AND chapter_id IN ?", formID, groups).
		Order("chapter_id").Pluck("chapter_id", &targets).Error; err != nil {
		return nil, err
	}
	sent := map[string]bool{}
	for _, g := range answeredAs {
		sent[g] = true
	}
	left := []string{}
	for _, g := range targets {
		if !sent[g] {
			sent[g] = true
			left = append(left, g)
		}
	}
	return left, nil
}
