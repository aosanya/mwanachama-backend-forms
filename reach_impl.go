package mwanachamaforms

import (
	"context"
	"errors"
	"fmt"

	"github.com/aosanya/mwanachama-backend-forms/models"
)

type reachedOnlyKey struct{}

func OnlyReached(ctx context.Context, callerID string) context.Context {
	return context.WithValue(ctx, reachedOnlyKey{}, callerID)
}

func unnarrowed(ctx context.Context) context.Context {
	return context.WithValue(ctx, reachedOnlyKey{}, nil)
}

func narrowedTo(ctx context.Context) (string, bool) {
	callerID, narrowed := ctx.Value(reachedOnlyKey{}).(string)
	return callerID, narrowed
}

func IsNarrowed(ctx context.Context) bool {
	_, narrowed := narrowedTo(ctx)
	return narrowed
}

func (m *formManager) hiddenFromCaller(ctx context.Context, f models.Form) (bool, error) {
	unreached, err := m.unreachedByCaller(ctx, f)
	if err != nil || !unreached {
		return false, err
	}
	callerID, _ := narrowedTo(ctx)
	if !models.VisibleToMembers(f.Status) || callerID == "" {
		return true, nil
	}
	sent, err := m.hasSent(ctx, callerID, f.ID)
	return !sent, err
}

func (m *formManager) unreachedByCaller(ctx context.Context, f models.Form) (bool, error) {
	callerID, narrowed := narrowedTo(ctx)
	if !narrowed {
		return false, nil
	}
	if !models.VisibleToMembers(f.Status) || callerID == "" {
		return true, nil
	}
	reaches, err := m.reaches(ctx, callerID, f)
	if err != nil || reaches {
		return false, err
	}
	came, err := m.cameByLink(ctx, callerID, f.ID)
	return !came, err
}

func (m *formManager) hasSent(ctx context.Context, callerID, formID string) (bool, error) {
	var held int64
	err := m.q(ctx, roleSubmission).Where("form_id = ? AND member_id = ? AND withdrawn_at = ''", formID, callerID).Count(&held).Error
	return held > 0, err
}

func (m *formManager) reaches(ctx context.Context, callerID string, f models.Form) (bool, error) {
	if f.Standing {
		nobody, err := m.sentToNobody(ctx, f.ID)
		if err != nil || nobody {
			return nobody, err
		}
		group, err := m.standingGroup(ctx, callerID, f.ID, "")
		if err != nil || group != "" {
			return group != "", err
		}
		return m.aimedAtPerson(ctx, callerID, f.ID)
	}
	through, err := m.reachesThroughGroups(ctx, callerID, f.ID)
	if err != nil || through {
		return through, err
	}
	return m.aimedAtPerson(ctx, callerID, f.ID)
}

func (m *formManager) aimedAtPerson(ctx context.Context, personID, formID string) (bool, error) {
	var held int64
	err := m.q(ctx, roleTarget).Where("form_id = ? AND person_id = ?", formID, personID).Count(&held).Error
	return held > 0, err
}

func (m *formManager) formsAimedAtPerson(ctx context.Context, personID string) ([]string, error) {
	var ids []string
	err := m.q(ctx, roleTarget).Where("person_id = ?", personID).Pluck("form_id", &ids).Error
	return ids, err
}

func (m *formManager) reachesThroughGroups(ctx context.Context, callerID, formID string) (bool, error) {
	if m.groups == nil {
		return false, nil
	}
	groups, err := m.groups(ctx, callerID)
	if err != nil || len(groups) == 0 {
		return false, err
	}
	reached, err := m.reachedThrough(ctx, groups)
	if err != nil {
		return false, err
	}
	_, reaches := reached[formID]
	return reaches, nil
}

func (m *formManager) formHiddenFromCaller(ctx context.Context, formID string) (bool, error) {
	if _, narrowed := narrowedTo(ctx); !narrowed {
		return false, nil
	}
	if _, err := m.Get(ctx, formID); err != nil {
		if errors.Is(err, ErrFormNotFound) {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

func (m *formManager) questionHiddenFromCaller(ctx context.Context, questionID string) (bool, error) {
	if _, narrowed := narrowedTo(ctx); !narrowed {
		return false, nil
	}
	q, err := m.findQuestion(ctx, questionID)
	if err != nil {
		if errors.Is(err, ErrQuestionNotFound) {
			return true, nil
		}
		return false, err
	}
	return m.formHiddenFromCaller(ctx, q.FormID)
}

func (m *formManager) refuseUnreachedPerson(ctx context.Context, f models.Form, memberID string) error {
	reaches, err := m.reaches(ctx, memberID, f)
	if err != nil {
		return fmt.Errorf("SubmitAnswers: %w", err)
	}
	if !reaches {
		return fmt.Errorf("%w: the person is not in the audience of any group the form was sent to", ErrInvalidAnswer)
	}
	return nil
}
